package sample

//gpui:refineable
type Auto struct {
	Count int
	Label string
}

func DefaultAuto() Auto {
	return Auto{Count: 1, Label: "default"}
}

//gpui:refineable Debug, Default=CustomOverride
type Overridden struct {
	Count int
}

func DefaultOverridden() Overridden {
	return Overridden{Count: 1}
}

//gpui:refineable Default=ExternalDefault
type CrossFile struct {
	Enabled bool
}

//gpui:refineable
type NoDefault struct {
	Count int
}

func DefaultNoDefault(n int) NoDefault {
	return NoDefault{Count: n}
}

func (NoDefault) DefaultNoDefault() NoDefault {
	return NoDefault{Count: 2}
}

//gpui:refineable
type PtrReturn struct {
	Count int
}

func DefaultPtrReturn() *PtrReturn {
	return &PtrReturn{Count: 3}
}
