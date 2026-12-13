package interfaces

type IdentifiableValidatable[M any] interface {
	*M
	Validatable
	Identifiable
}
