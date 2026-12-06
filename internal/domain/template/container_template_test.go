package template

import (
	"reflect"
	"testing"
)

func TestNewContainerTemplateは正規化すると同じマウントをまとめる(t *testing.T) {
	first, err := NewMount("/data/", "data")
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewMount("/data", "./data")
	if err != nil {
		t.Fatal(err)
	}
	containerTemplate, err := NewContainerTemplate("app", Target, nil, []Mount{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if want := []Mount{{TargetPath: "/data", SourcePath: "data"}}; !reflect.DeepEqual(containerTemplate.Mounts, want) {
		t.Fatalf("mounts = %#v", containerTemplate.Mounts)
	}
	other, err := NewMount("/data", "other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewContainerTemplate("app", Target, nil, []Mount{first, other}); err == nil {
		t.Fatal("different sources at the same path were accepted")
	}
}

func TestNewUnresolvedTemplateは安全な名前が同じターゲットを受け付ける(t *testing.T) {
	source, err := NewSourceTemplate(".", "main")
	if err != nil {
		t.Fatal(err)
	}
	var specs []TargetCellSpec
	for _, name := range []string{"API", "api", "a p i"} {
		spec, err := NewTargetCellSpec(name, &source, nil)
		if err != nil {
			t.Fatal(err)
		}
		specs = append(specs, spec)
	}
	if _, err := NewUnresolvedTemplate("feat", nil, specs, nil); err != nil {
		t.Fatal(err)
	}
}
