package schema

// Trait is a field bundle a doctype composes.
type Trait struct {
	Name   string
	Fields []string
	specs  []*field
}

// Singleton is a shared field and the doctypes it applies to.
type Singleton struct {
	Name      string
	AppliesTo []string
	spec      *field
}

func (s *Schema) Trait(name string) *Trait {
	for _, t := range s.Traits {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// loadTraits reads traits.yaml: field bundles a doctype composes.
func (s *Schema) loadTraits() error {
	var traits struct {
		Traits Ordered[Ordered[*field]] `yaml:"traits"`
	}
	if err := readStrict(s.Dir, "traits.yaml", &traits, "traits"); err != nil {
		return err
	}
	for i, name := range traits.Traits.Keys {
		fs := traits.Traits.Vals[i]
		t := &Trait{Name: name, Fields: fs.Keys, specs: fs.Vals}
		for j, fname := range fs.Keys {
			f := fs.Vals[j]
			f.Name = fname
			if err := s.bind(f, atField, "traits.yaml"); err != nil {
				return err
			}
		}
		s.Traits = append(s.Traits, t)
	}
	return nil
}

// loadSingletons reads singletons.yaml: shared fields that form no bundle.
func (s *Schema) loadSingletons() error {
	var singles struct {
		Fields Ordered[*field] `yaml:"fields"`
	}
	if err := readStrict(s.Dir, "singletons.yaml", &singles, "fields"); err != nil {
		return err
	}
	for i, name := range singles.Fields.Keys {
		f := singles.Fields.Vals[i]
		f.Name = name
		if err := s.bind(f, atSingleton, "singletons.yaml"); err != nil {
			return err
		}
		s.Singletons = append(s.Singletons, &Singleton{Name: name, AppliesTo: f.AppliesTo, spec: f})
	}
	return nil
}
