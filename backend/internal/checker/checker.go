package checker

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"deploycheck/backend/internal/domain"
	"gopkg.in/yaml.v3"
)

var ErrEmptyManifest = errors.New("manifest does not contain any Kubernetes resources")

type Resource struct {
	Kind      string
	Name      string
	Namespace string
	Raw       map[string]any
}

type Inventory struct {
	Resources []Resource
	Workloads []Resource
	Services  []Resource
}

func Parse(manifest string) ([]Resource, error) {
	decoder := yaml.NewDecoder(bytes.NewBufferString(manifest))
	resources := make([]Resource, 0)
	for document := 1; ; document++ {
		var raw map[string]any
		err := decoder.Decode(&raw)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("document %d: %w", document, err)
		}
		if len(raw) == 0 {
			continue
		}
		kind, _ := raw["kind"].(string)
		metadata := object(raw, "metadata")
		name, _ := metadata["name"].(string)
		namespace, _ := metadata["namespace"].(string)
		resources = append(resources, Resource{
			Kind: strings.TrimSpace(kind), Name: strings.TrimSpace(name),
			Namespace: strings.TrimSpace(namespace), Raw: raw,
		})
	}
	if len(resources) == 0 {
		return nil, ErrEmptyManifest
	}
	return resources, nil
}

func BuildInventory(resources []Resource) Inventory {
	inv := Inventory{Resources: resources}
	for _, resource := range resources {
		switch resource.Kind {
		case "Deployment", "StatefulSet", "DaemonSet":
			inv.Workloads = append(inv.Workloads, resource)
		case "Service":
			inv.Services = append(inv.Services, resource)
		}
	}
	return inv
}

func Evaluate(inv Inventory, environment string) []domain.Finding {
	findings := make([]domain.Finding, 0)
	for _, resource := range inv.Resources {
		ref := resourceRef(resource)
		if resource.Kind == "" {
			findings = append(findings, finding("resource-kind", "Resource kind is missing", domain.SeverityError, ref,
				"Every manifest document must declare a Kubernetes kind.", "Set the top-level kind field."))
		}
		if resource.Name == "" {
			findings = append(findings, finding("resource-name", "Resource name is missing", domain.SeverityError, ref,
				"The resource cannot be addressed without metadata.name.", "Set metadata.name to a stable, DNS-compatible name."))
		}
		if environment == "production" && resource.Namespace == "" {
			findings = append(findings, finding("explicit-namespace", "Namespace is implicit", domain.SeverityWarning, ref,
				"Production resources should not rely on the current kubectl namespace.", "Set metadata.namespace explicitly."))
		}
	}

	if len(inv.Workloads) == 0 {
		findings = append(findings, finding("no-workload", "No supported workload found", domain.SeverityError, "manifest",
			"The manifest must include a Deployment, StatefulSet, or DaemonSet to evaluate rollout readiness.", "Add a supported workload resource."))
	}

	for _, workload := range inv.Workloads {
		findings = append(findings, evaluateWorkload(workload, environment)...)
	}
	for _, service := range inv.Services {
		findings = append(findings, evaluateService(service, inv.Workloads, environment)...)
	}

	sort.SliceStable(findings, func(i, j int) bool {
		return severityRank(findings[i].Severity) > severityRank(findings[j].Severity)
	})
	return findings
}

func Summarize(resourceCount int, findings []domain.Finding) domain.Summary {
	summary := domain.Summary{Score: 100, Resources: resourceCount}
	for _, item := range findings {
		switch item.Severity {
		case domain.SeverityError:
			summary.Errors++
			summary.Score -= 20
		case domain.SeverityWarning:
			summary.Warnings++
			summary.Score -= 6
		case domain.SeverityInfo:
			summary.Informational++
		}
	}
	if summary.Score < 0 {
		summary.Score = 0
	}
	switch {
	case summary.Errors > 0:
		summary.Decision = "blocked"
	case summary.Warnings > 0:
		summary.Decision = "review"
	default:
		summary.Decision = "ready"
	}
	return summary
}

func evaluateWorkload(workload Resource, environment string) []domain.Finding {
	ref := resourceRef(workload)
	findings := make([]domain.Finding, 0)
	spec := object(workload.Raw, "spec")
	template := object(spec, "template")
	podSpec := object(template, "spec")
	containers := objects(podSpec, "containers")

	if environment == "production" && workload.Kind != "DaemonSet" {
		replicas := intValue(spec["replicas"], 1)
		if replicas < 2 {
			findings = append(findings, finding("replicas", "Single replica in production", domain.SeverityWarning, ref,
				"A single pod leaves the workload unavailable during failures or routine maintenance.", "Run at least two replicas, or document why downtime is acceptable."))
		}
	}
	if len(containers) == 0 {
		return append(findings, finding("containers", "No containers defined", domain.SeverityError, ref,
			"The pod template does not contain a container specification.", "Add at least one container under spec.template.spec.containers."))
	}

	podSecurity := object(podSpec, "securityContext")
	podRunsAsNonRoot, _ := podSecurity["runAsNonRoot"].(bool)
	for index, container := range containers {
		name, _ := container["name"].(string)
		if name == "" {
			name = "container-" + strconv.Itoa(index+1)
		}
		containerRef := ref + "/" + name
		image, _ := container["image"].(string)
		switch {
		case image == "":
			findings = append(findings, finding("image-missing", "Container image is missing", domain.SeverityError, containerRef,
				"The container cannot start without an image.", "Set the container image to an immutable version or digest."))
		case usesMutableTag(image):
			severity := domain.SeverityWarning
			if environment == "production" {
				severity = domain.SeverityError
			}
			findings = append(findings, finding("image-pin", "Image is not pinned", severity, containerRef,
				fmt.Sprintf("%q can resolve to different content over time.", image), "Pin the image to a version tag or, preferably, a digest."))
		}

		resources := object(container, "resources")
		requests := object(resources, "requests")
		limits := object(resources, "limits")
		if !hasValues(requests, "cpu", "memory") {
			findings = append(findings, finding("resource-requests", "Resource requests are incomplete", domain.SeverityWarning, containerRef,
				"The scheduler cannot make reliable placement decisions without CPU and memory requests.", "Set both resources.requests.cpu and resources.requests.memory."))
		}
		if !hasValues(limits, "cpu", "memory") {
			findings = append(findings, finding("resource-limits", "Resource limits are incomplete", domain.SeverityWarning, containerRef,
				"An unconstrained container can consume capacity needed by neighboring workloads.", "Set CPU and memory limits based on observed usage."))
		}
		if object(container, "readinessProbe") == nil {
			severity := domain.SeverityWarning
			if environment == "production" {
				severity = domain.SeverityError
			}
			findings = append(findings, finding("readiness-probe", "Readiness probe is missing", severity, containerRef,
				"Traffic may reach the container before it is able to serve requests.", "Add a readiness probe that reflects whether the application can accept traffic."))
		}
		if object(container, "livenessProbe") == nil {
			findings = append(findings, finding("liveness-probe", "Liveness probe is missing", domain.SeverityWarning, containerRef,
				"Kubernetes cannot detect and restart a process that is alive but stuck.", "Add a conservative liveness probe after startup behavior is understood."))
		}

		security := object(container, "securityContext")
		containerRunsAsNonRoot, _ := security["runAsNonRoot"].(bool)
		if !podRunsAsNonRoot && !containerRunsAsNonRoot {
			findings = append(findings, finding("non-root", "Non-root execution is not enforced", domain.SeverityWarning, containerRef,
				"The container may run as root if the image default allows it.", "Set securityContext.runAsNonRoot to true at pod or container level."))
		}
		if privileged, _ := security["privileged"].(bool); privileged {
			findings = append(findings, finding("privileged", "Privileged container", domain.SeverityError, containerRef,
				"Privileged mode grants broad access to the host and bypasses container isolation.", "Remove privileged mode and grant only the capabilities the process needs."))
		}
		if allow, exists := security["allowPrivilegeEscalation"]; !exists || allow != false {
			findings = append(findings, finding("privilege-escalation", "Privilege escalation is not disabled", domain.SeverityWarning, containerRef,
				"The process may be able to gain more privileges than its parent.", "Set securityContext.allowPrivilegeEscalation to false."))
		}
	}

	if environment == "production" && workload.Kind == "Deployment" {
		strategy := object(spec, "strategy")
		strategyType, _ := strategy["type"].(string)
		if strategyType == "Recreate" {
			findings = append(findings, finding("rollout-strategy", "Recreate deployment strategy", domain.SeverityWarning, ref,
				"Recreate terminates the old version before the replacement becomes available.", "Use RollingUpdate unless the workload cannot run two versions concurrently."))
		}
	}
	return findings
}

func evaluateService(service Resource, workloads []Resource, environment string) []domain.Finding {
	ref := resourceRef(service)
	findings := make([]domain.Finding, 0)
	spec := object(service.Raw, "spec")
	selector := stringMap(object(spec, "selector"))
	if len(selector) == 0 {
		findings = append(findings, finding("service-selector", "Service has no selector", domain.SeverityWarning, ref,
			"The service will not automatically route to pods from these workloads.", "Set spec.selector or document the manually managed Endpoints."))
	} else if !selectorMatchesAny(selector, workloads) {
		findings = append(findings, finding("selector-match", "Service selector matches no workload", domain.SeverityError, ref,
			"None of the submitted pod templates contain all service selector labels.", "Align spec.selector with spec.template.metadata.labels on a workload."))
	}
	serviceType, _ := spec["type"].(string)
	if environment == "production" && serviceType == "LoadBalancer" {
		findings = append(findings, finding("public-service", "LoadBalancer exposure needs review", domain.SeverityWarning, ref,
			"A LoadBalancer service may create an externally reachable endpoint depending on cloud defaults.", "Confirm the service annotations, allowed source ranges, and intended exposure."))
	}
	return findings
}

func selectorMatchesAny(selector map[string]string, workloads []Resource) bool {
	for _, workload := range workloads {
		spec := object(workload.Raw, "spec")
		template := object(spec, "template")
		metadata := object(template, "metadata")
		labels := stringMap(object(metadata, "labels"))
		matches := true
		for key, value := range selector {
			if labels[key] != value {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func finding(id, title string, severity domain.Severity, resource, message, remediation string) domain.Finding {
	return domain.Finding{ID: id, Title: title, Severity: severity, Resource: resource, Message: message, Remediation: remediation}
}

func resourceRef(resource Resource) string {
	kind := resource.Kind
	if kind == "" {
		kind = "Unknown"
	}
	name := resource.Name
	if name == "" {
		name = "unnamed"
	}
	return kind + "/" + name
}

func object(parent map[string]any, key string) map[string]any {
	if parent == nil {
		return nil
	}
	value, _ := parent[key].(map[string]any)
	return value
}

func objects(parent map[string]any, key string) []map[string]any {
	if parent == nil {
		return nil
	}
	items, _ := parent[key].([]any)
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if value, ok := item.(map[string]any); ok {
			result = append(result, value)
		}
	}
	return result
}

func stringMap(source map[string]any) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		if text, ok := value.(string); ok {
			result[key] = text
		}
	}
	return result
}

func hasValues(values map[string]any, keys ...string) bool {
	for _, key := range keys {
		value, exists := values[key]
		if !exists || fmt.Sprint(value) == "" {
			return false
		}
	}
	return true
}

func intValue(value any, fallback int) int {
	switch number := value.(type) {
	case int:
		return number
	case int64:
		return int(number)
	case uint64:
		return int(number)
	case float64:
		return int(number)
	default:
		parsed, err := strconv.Atoi(fmt.Sprint(value))
		if err != nil {
			return fallback
		}
		return parsed
	}
}

func usesMutableTag(image string) bool {
	withoutDigest := strings.SplitN(image, "@", 2)
	if len(withoutDigest) == 2 && withoutDigest[1] != "" {
		return false
	}
	lastSlash := strings.LastIndex(image, "/")
	lastColon := strings.LastIndex(image, ":")
	if lastColon <= lastSlash {
		return true
	}
	return strings.EqualFold(image[lastColon+1:], "latest")
}

func severityRank(severity domain.Severity) int {
	switch severity {
	case domain.SeverityError:
		return 3
	case domain.SeverityWarning:
		return 2
	default:
		return 1
	}
}
