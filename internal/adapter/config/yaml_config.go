package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/hgsg11/paracell/internal/domain/template"
	"gopkg.in/yaml.v3"
)

type YAMLConfigAdapter struct {
	Path string
}

func NewYAMLConfigAdapter(path string) YAMLConfigAdapter { return YAMLConfigAdapter{Path: path} }

type yamlProviders struct {
	Source        string `yaml:"source"`
	Container     string `yaml:"container,omitempty"`
	Workspace     string `yaml:"workspace"`
	Notifications string `yaml:"notifications,omitempty"`
	Review        string `yaml:"review,omitempty"`
}

type yamlConfig struct {
	Project struct {
		Name string `yaml:"name"`
	} `yaml:"project"`
	Providers yamlProviders              `yaml:"providers"`
	Prefixes  map[string]string          `yaml:"prefixes,omitempty"`
	Workspace *rawWorkspaceConfig        `yaml:"workspace,omitempty"`
	Templates map[string]rawYAMLTemplate `yaml:"templates"`
}

// rawWorkspaceConfig is the workspace section, shared by every template.
type rawWorkspaceConfig struct {
	Copy []string `yaml:"copy,omitempty"`
}

func (raw *rawWorkspaceConfig) UnmarshalYAML(node *yaml.Node) error {
	type plain rawWorkspaceConfig
	if err := node.Decode((*plain)(raw)); err != nil {
		return err
	}
	if err := validateYAMLFields(node, "copy"); err != nil {
		return fmt.Errorf("workspace: %w", err)
	}
	return nil
}

type rawYAMLTemplate struct {
	Commander    *rawCommanderCellSpec        `yaml:"commanderCell,omitempty"`
	Targets      map[string]rawTargetCellSpec `yaml:"targets,omitempty"`
	Dependencies []string                     `yaml:"dependencies,omitempty"`
}

func (raw *rawYAMLTemplate) UnmarshalYAML(node *yaml.Node) error {
	type plain rawYAMLTemplate
	if err := node.Decode((*plain)(raw)); err != nil {
		return err
	}
	return validateYAMLFields(node, "commanderCell", "targets", "dependencies")
}

type rawCommanderCellSpec struct {
	Name      string                `yaml:"name"`
	Workspace *rawWorkspaceTemplate `yaml:"workspace,omitempty"`
}

func (raw *rawCommanderCellSpec) UnmarshalYAML(node *yaml.Node) error {
	type plain rawCommanderCellSpec
	if err := node.Decode((*plain)(raw)); err != nil {
		return err
	}
	return validateYAMLFields(node, "name", "workspace")
}

type rawTargetCellSpec struct {
	Source     *rawRepositoryTemplate  `yaml:"source,omitempty"`
	Containers map[string]rawContainer `yaml:"containers,omitempty"`
}

func (raw *rawTargetCellSpec) UnmarshalYAML(node *yaml.Node) error {
	type plain rawTargetCellSpec
	if err := node.Decode((*plain)(raw)); err != nil {
		return err
	}
	return validateYAMLFields(node, "source", "containers")
}

// rejectRemovedTemplateFields reports the removed inheritance fields with a
// migration hint instead of the generic unsupported-field error.
func rejectRemovedTemplateFields(data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	root := doc.Content[0]
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "templates" || root.Content[i+1].Kind != yaml.MappingNode {
			continue
		}
		templates := root.Content[i+1]
		for j := 0; j+1 < len(templates.Content); j += 2 {
			body := templates.Content[j+1]
			if body.Kind != yaml.MappingNode {
				continue
			}
			for k := 0; k+1 < len(body.Content); k += 2 {
				if field := body.Content[k].Value; field == "extends" || field == "abstract" {
					return fmt.Errorf("template %q: field %q was removed because template inheritance is no longer supported; migrate by writing the parent's commanderCell, targets and dependencies directly in each template, then delete the parent template", templates.Content[j].Value, field)
				}
			}
		}
	}
	return nil
}

func validateYAMLFields(node *yaml.Node, allowed ...string) error {
	allowedFields := make(map[string]struct{}, len(allowed))
	for _, field := range allowed {
		allowedFields[field] = struct{}{}
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		field := node.Content[i].Value
		if _, ok := allowedFields[field]; !ok {
			return fmt.Errorf("field %q is not supported", field)
		}
	}
	return nil
}

type rawRepositoryTemplate struct {
	Path *string `yaml:"path,omitempty"`
	Base *string `yaml:"base,omitempty"`
}

type rawContainer struct {
	Environment map[string]string `yaml:"environment,omitempty"`
	Files       map[string]string `yaml:"files,omitempty"`
}

type rawWorkspaceTemplate struct {
	Windows *[]rawWindow `yaml:"windows,omitempty"`
}

type rawWindow struct {
	Name    string `yaml:"name"`
	Command string `yaml:"command"`
}

func (a YAMLConfigAdapter) Load(ctx context.Context) (template.Templates, error) {
	_ = ctx
	data, err := os.ReadFile(a.Path)
	if err != nil {
		return template.Templates{}, err
	}
	if err := rejectRemovedTemplateFields(data); err != nil {
		return template.Templates{}, err
	}
	var raw yamlConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return template.Templates{}, err
	}
	if raw.Providers.Source == "" {
		return template.Templates{}, fmt.Errorf("providers.source is required")
	}
	sourceDriver, err := template.NewSourceDriverType(raw.Providers.Source)
	if err != nil {
		return template.Templates{}, err
	}
	workspaceDriver, err := template.NewWorkspaceDriverType(raw.Providers.Workspace)
	if err != nil {
		return template.Templates{}, err
	}
	notificationDriver, err := template.NewNotificationDriverType(raw.Providers.Notifications)
	if err != nil {
		return template.Templates{}, err
	}
	reviewDriver, err := template.NewReviewDriverType(raw.Providers.Review)
	if err != nil {
		return template.Templates{}, err
	}
	items := make([]template.Template, 0, len(raw.Templates))
	for _, name := range sortedMapKeys(raw.Templates) {
		domainTemplate, err := raw.Templates[name].toDomain(name)
		if err != nil {
			return template.Templates{}, err
		}
		items = append(items, domainTemplate)
	}
	var workspaceCopy []string
	if raw.Workspace != nil {
		workspaceCopy = raw.Workspace.Copy
	}
	templates, err := template.NewTemplates(raw.Project.Name, items, workspaceDriver, template.NewContainerDriverType(raw.Providers.Container), sourceDriver, notificationDriver, raw.Prefixes, workspaceCopy)
	if err != nil {
		return template.Templates{}, err
	}
	templates.ReviewDriverType = reviewDriver
	return templates, nil
}

func (raw rawYAMLTemplate) toDomain(name string) (template.Template, error) {
	var commander *template.CommanderCellSpec
	if raw.Commander != nil {
		parsed, err := raw.Commander.toDomain()
		if err != nil {
			return template.Template{}, fmt.Errorf("template %q: %w", name, err)
		}
		commander = &parsed
	}
	targets := make([]template.TargetCellSpec, 0, len(raw.Targets))
	for _, targetName := range sortedMapKeys(raw.Targets) {
		value := raw.Targets[targetName]
		var source *template.SourceTemplate
		if value.Source != nil {
			parsed, err := template.NewPartialSourceTemplate(value.Source.Path, value.Source.Base)
			if err != nil {
				return template.Template{}, fmt.Errorf("target cell %q source: %w", targetName, err)
			}
			source = &parsed
		}
		containers := make([]template.ContainerTemplate, 0, len(value.Containers))
		for _, containerName := range sortedMapKeys(value.Containers) {
			container, err := containerTemplate(containerName, template.Target, value.Containers[containerName])
			if err != nil {
				return template.Template{}, fmt.Errorf("target cell %q: %w", targetName, err)
			}
			containers = append(containers, container)
		}
		target, err := template.NewTargetCellSpec(targetName, source, containers)
		if err != nil {
			return template.Template{}, err
		}
		targets = append(targets, target)
	}
	dependencies := make([]template.DependencyCellSpec, 0, len(raw.Dependencies))
	for _, dependencyName := range raw.Dependencies {
		dependency, err := template.NewDependencyCellSpec(dependencyName)
		if err != nil {
			return template.Template{}, err
		}
		dependencies = append(dependencies, dependency)
	}
	return template.NewUnresolvedTemplate(name, commander, targets, dependencies)
}

func (raw rawCommanderCellSpec) toDomain() (template.CommanderCellSpec, error) {
	if raw.Workspace == nil {
		return template.CommanderCellSpec{}, fmt.Errorf("commanderCell.workspace is required")
	}
	windows := []template.Window{}
	if raw.Workspace.Windows != nil {
		for _, rawWindow := range *raw.Workspace.Windows {
			window, err := template.NewWindow(rawWindow.Name, rawWindow.Command)
			if err != nil {
				return template.CommanderCellSpec{}, err
			}
			windows = append(windows, window)
		}
	}
	return template.NewCommanderCellSpec(raw.Name, template.NewWorkspaceTemplate(windows))
}

func containerTemplate(name string, mode template.Mode, raw rawContainer) (template.ContainerTemplate, error) {
	environments := make([]template.Environment, 0, len(raw.Environment))
	for _, environmentName := range sortedMapKeys(raw.Environment) {
		environment, err := template.NewEnvironment(environmentName, raw.Environment[environmentName])
		if err != nil {
			return template.ContainerTemplate{}, err
		}
		environments = append(environments, environment)
	}
	mounts := make([]template.Mount, 0, len(raw.Files))
	for _, target := range sortedMapKeys(raw.Files) {
		mount, err := template.NewMount(target, raw.Files[target])
		if err != nil {
			return template.ContainerTemplate{}, fmt.Errorf("container %q: %w", name, err)
		}
		mounts = append(mounts, mount)
	}
	return template.NewContainerTemplate(name, mode, environments, mounts)
}

func sortedMapKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (a YAMLConfigAdapter) ConfigExists(ctx context.Context) (bool, error) {
	_ = ctx
	_, err := os.Stat(a.Path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (a YAMLConfigAdapter) SaveConfig(ctx context.Context, cfg template.Templates) error {
	_ = ctx
	if err := os.MkdirAll(filepath.Join(filepath.Dir(a.Path), ".paracell"), 0o755); err != nil {
		return err
	}
	raw := yamlConfig{
		Providers: yamlProviders{
			Source: string(cfg.SourceDriverType), Container: string(cfg.ContainerDriverType),
			Workspace: string(cfg.WorkspaceDriverType), Notifications: string(cfg.NotificationDriverType),
		},
		Templates: make(map[string]rawYAMLTemplate, len(cfg.Templates)),
		Prefixes:  cfg.Prefixes,
	}
	raw.Project.Name = cfg.ProjectName
	if cfg.ReviewDriverType.Enabled() {
		raw.Providers.Review = string(cfg.ReviewDriverType)
	}
	if len(cfg.WorkspaceCopy) > 0 {
		raw.Workspace = &rawWorkspaceConfig{Copy: append([]string(nil), cfg.WorkspaceCopy...)}
	}
	for _, item := range cfg.Templates {
		entry := rawYAMLTemplate{}
		entry.Targets = make(map[string]rawTargetCellSpec, len(item.Targets))
		for _, target := range item.Targets {
			rawTarget := rawTargetCellSpec{Containers: make(map[string]rawContainer, len(target.Containers))}
			if target.Source != nil {
				source := *target.Source
				rawTarget.Source = &rawRepositoryTemplate{Path: stringPointer(source.Path), Base: stringPointer(source.Base)}
			}
			for _, container := range target.Containers {
				rawTarget.Containers[container.Name] = *rawContainerFromTemplate(container)
			}
			entry.Targets[target.Name] = rawTarget
		}
		entry.Dependencies = make([]string, 0, len(item.Dependencies))
		for _, dependency := range item.Dependencies {
			entry.Dependencies = append(entry.Dependencies, dependency.Name)
		}
		if item.Commander != nil {
			commander := item.Commander
			workspaceWindows := make([]rawWindow, 0, len(commander.Workspace.Windows))
			for _, window := range commander.Workspace.Windows {
				workspaceWindows = append(workspaceWindows, rawWindow{Name: window.Name, Command: window.Command})
			}
			rawCommander := &rawCommanderCellSpec{
				Name:      commander.Name,
				Workspace: &rawWorkspaceTemplate{Windows: &workspaceWindows},
			}
			entry.Commander = rawCommander
		}
		raw.Templates[item.Name] = entry
	}
	data, err := yaml.Marshal(raw)
	if err != nil {
		return err
	}
	return os.WriteFile(a.Path, data, 0o644)
}

func rawContainerFromTemplate(container template.ContainerTemplate) *rawContainer {
	environment := make(map[string]string, len(container.Environments))
	for _, item := range container.Environments {
		environment[item.Name] = item.Value
	}
	files := make(map[string]string, len(container.Mounts))
	for _, mount := range container.Mounts {
		files[mount.TargetPath] = mount.SourcePath
	}
	return &rawContainer{Environment: environment, Files: files}
}

func stringPointer(value string) *string {
	return &value
}
