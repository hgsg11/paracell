package cell

type Environment struct {
	name  string
	value string
}

func NewEnvironment(name string, value string) Environment {
	return Environment{name: name, value: value}
}

func (e Environment) Name() string { return e.name }

func (e Environment) Value() string { return e.value }
