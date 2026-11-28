package check

import (
	"github.com/sebjwallace/associative-memory-programming/internal/syntax"
	"github.com/sebjwallace/associative-memory-programming/internal/value"
)

// write checks write fruit using words <"apple", "red"> fixed: structure put
// into a volume, giving the new assembly (chapter 7.3). Writing is the one
// thing that changes the substrate, so it is only allowed on a volume that may
// be written to here (chapter 10.2).
func (checker *checker) write(write *syntax.Write, in *scope) (value.Type, bool) {
	volume := write.Volume
	volumeType, ok := checker.name(volume, in)
	if !ok {
		return value.NoType, false
	}
	found := in.visible[volume.Text]
	switch {
	case volumeType.Kind == value.SpaceKind:
		checker.report(volume.Start, volume.End, "%s is a space, and spaces hold activity, not structure: assemblies are "+
			"written into volumes (whether structure forms in spaces is an open question, chapter 13.11)", volume.Text)
		return value.NoType, false
	case volumeType.Kind != value.VolumeKind:
		checker.report(volume.Start, volume.End, "%s is %s: structure is written into a volume", volume.Text, volumeType.Describe())
		return value.NoType, false
	case !found.writable && in.test != nil:
		checker.report(volume.Start, volume.End, "a test only reads the program's volumes, so it can't write into %s: "+
			"a test examines the program and never changes it. To write, make a volume in the test", volume.Text)
		ok = false
	case !found.writable && in.function != nil:
		checker.report(volume.Start, volume.End, "%s may only read %s: to write to it, mark the parameter mut, as in (%s: mut Volume)",
			in.function.Name.Text, volume.Text, volume.Text)
		ok = false
	}

	var encoder *value.Encoder
	if write.Using != nil {
		encoderType, encoderOK := checker.name(*write.Using, in)
		switch {
		case !encoderOK:
			ok = false
		case encoderType.Kind != value.EncoderKind:
			checker.report(write.Using.Start, write.Using.End, "using names the encoder the labels come from, but %s is %s",
				write.Using.Text, encoderType.Describe())
			ok = false
		default:
			if known, constant := checker.constant(&syntax.NameRef{Name: *write.Using}, in); constant {
				encoder = known.(*value.Encoder)
			}
		}
	}

	cellsType := value.CellSetType(volume.Text)
	for _, element := range write.Elements {
		if literal, isLabel := element.(*syntax.Literal); isLabel && literal.Token.Kind == syntax.TextLit {
			ok = checker.writtenLabel(write, literal, encoder) && ok
			continue
		}
		elementType, elementOK := checker.expr(element, in)
		if !elementOK {
			ok = false
			continue
		}
		switch elementType {
		case value.EncodingType, value.ListType(value.EncodingType), cellsType:
		default:
			if elementType.Kind == value.CellSetKind {
				checker.reportAt(element, "an assembly of %s binds cells of %s, but this is %s: cell sets of different volumes never mix",
					volume.Text, volume.Text, elementType.Describe())
			} else {
				checker.reportAt(element, "an assembly binds labels, encodings or cells of %s, but this is %s",
					volume.Text, elementType.Describe())
			}
			ok = false
		}
	}
	if !ok {
		return value.NoType, false
	}
	if found.volume != nil {
		ok = checker.knownWrite(write, in, found.volume, encoder)
	}
	return value.AssemblyType(volume.Text), ok
}

// writtenLabel checks a label in an assembly: it needs the encoder it comes
// from, named once with using.
func (checker *checker) writtenLabel(write *syntax.Write, label *syntax.Literal, encoder *value.Encoder) bool {
	if write.Using == nil {
		checker.reportAt(label, "say which encoder the label %s comes from: name it once, as in write %s using words <...>, "+
			"or write the encoding in full, as in words{%s}", label.Token.Text, write.Volume.Text, label.Token.Text)
		return false
	}
	if encoder != nil {
		text := label.Token.Text[1 : len(label.Token.Text)-1]
		if _, problem := encoder.Label(text, value.Source{}); problem != nil {
			checker.reportAt(label, "%s", problem.Error())
			return false
		}
	}
	return true
}

// knownWrite checks, before running, what an assembly written into a volume
// made from constants will bind, when everything it binds is constant.
func (checker *checker) knownWrite(write *syntax.Write, in *scope, volume *value.Volume, encoder *value.Encoder) bool {
	var encodings []value.Encoding
	for _, element := range write.Elements {
		if literal, isLabel := element.(*syntax.Literal); isLabel && literal.Token.Kind == syntax.TextLit {
			if encoder == nil {
				return true
			}
			encoding, _ := encoder.Label(literal.Token.Text[1:len(literal.Token.Text)-1], value.Source{})
			encodings = append(encodings, encoding)
			continue
		}
		known, constant := checker.constant(element, in)
		if !constant {
			return true // cells of a volume are never constant; checked when the program runs
		}
		encodings = append(encodings, encodingsOf(known)...)
	}
	named := &value.Volume{Name: write.Volume.Text, Size: volume.Size, Lowest: volume.Lowest, Highest: volume.Highest}
	cells, problem := value.FromEncodings(named, encodings)
	if problem == nil {
		_, problem = named.Write(cells, write.Fixed != nil, value.Source{})
	}
	if problem != nil {
		checker.reportAt(write, "%s", problem.Error())
		return false
	}
	return true
}
