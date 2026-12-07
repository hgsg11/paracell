package service

import (
	"github.com/hgsg11/paracell/internal/engine/domain/cell"
	"github.com/hgsg11/paracell/internal/engine/domain/template"
)

func BuildContainerResourcesService(group cell.CellGroup, targets []cell.TargetCell, dependencies []cell.DependencyCell, targetSpecs []template.TargetCellSpec) cell.ContainerResources {
	layout := cell.BuildCellResourceLayoutService(group, targets)
	items := make([]cell.ContainerResource, 0, len(targets)+len(dependencies))
	cellDirectory := ""
	for _, target := range targets {
		sourcePath := ""
		if _, ok := target.Source(); ok {
			sourcePath = layout.SourceWorktreePath(target.Name())
			cellDirectory = layout.CellDirectory()
		}
		for _, container := range target.Containers() {
			containerTemplate := findContainerTemplate(targetSpecs, target.Name(), container.SourceContainer())
			items = append(items, cell.NewTargetContainerResource(
				layout.ContainerName(target.Name(), container.SourceContainer()),
				target.Name(),
				layout.ContainerRole(target.Name(), container.SourceContainer()),
				sourcePath,
				container,
				cellEnvironments(containerTemplate.Environments),
				cellMounts(containerTemplate.Mounts),
			))
		}
	}
	for _, dependency := range dependencies {
		items = append(items, cell.NewDependencyContainerResource(dependency.Container()))
	}
	return cell.NewContainerResources(group.Name(), group.Project(), group.ResourcePrefix(), cellDirectory, items)
}

func findContainerTemplate(targetSpecs []template.TargetCellSpec, target string, container string) template.ContainerTemplate {
	for _, spec := range targetSpecs {
		if spec.Name != target {
			continue
		}
		for _, containerTemplate := range spec.Containers {
			if containerTemplate.Name == container {
				return containerTemplate
			}
		}
	}
	return template.ContainerTemplate{}
}

func cellEnvironments(environments []template.Environment) []cell.Environment {
	values := make([]cell.Environment, 0, len(environments))
	for _, environment := range environments {
		values = append(values, cell.NewEnvironment(environment.Name, environment.Value))
	}
	return values
}

func cellMounts(mounts []template.Mount) []cell.Mount {
	values := make([]cell.Mount, 0, len(mounts))
	for _, mount := range mounts {
		values = append(values, cell.NewMount(mount.TargetPath, mount.SourcePath))
	}
	return values
}
