# 6 · Encoders and encodings

**Status: Stable**, except where marked. Declared labels (6.4) are in progress, built as proposed.

## 6.1 Encoders

**Stable.** An encoder is the boundary between the outside world and the substrate. It turns input (text today;
readings, sound or images later) into encodings. An encoder is ordinary, deterministic code at the edge of a program,
declared so that its choices are visible.

```
let words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour")   // one cell per word
```

Encoders and volumes are **independent of each other**. An encoder knows nothing about volumes, and a volume knows
nothing about encoders. An encoder returns encodings that can be used for many things, one of which is a volume.

*Why:* each part stays simple and general, and the boundary with the world can be changed without touching the substrate.

An encoder states how wide its output is (the highest index it uses), so a volume too small for it is caught before
anything runs.

An encoder is an ordinary value: immutable and deterministic. It may be a `const`, and then everything it encodes from
constant text is known, and checked, before the program runs.

**In progress:** the full set of encoder options (6.4 describes what is built), and the built-in encoders AMP provides.

## 6.2 Encodings

**Stable.** An encoding is what an encoder returns for one step of input. It carries three things:

- **indexes:** which positions are active, as bare numbers that belong to no volume yet;
- **a label:** what they stand for, such as "apple";
- **a source:** where it came from (the input, file and position).

A whole input is a list of encodings, one per step:

```
let apple_line: List[Encoding] = words.encode("apple red sweet")

// apple_line[1]   "apple"   {1}    source: fruit.amp, line 4, word 1
// apple_line[2]   "red"     {2}    source: fruit.amp, line 4, word 2
// apple_line[3]   "sweet"   {3}    source: fruit.amp, line 4, word 3
```

**Sources begin here.** The system contract requires every piece of structure to keep its source. Only the encoder
knows where input came from, so the encoder is where provenance starts, and everything downstream carries it on.

**In progress:** what a source records. As built, it is where in the program the text was encoded and which step of
it this is (`line 4, word 2`), or that a label was asked for by name (`line 9, by label`). Input from outside the program
(files, readings) will need its own sources, and text written in one place and encoded in another would ideally carry
where it was written.

## 6.3 From encodings to cell sets

**Stable.** A volume turns an encoding into one of its own cell sets:

```
let apple_word: CellSet[fruit] = fruit{apple_line[1]}      // one step
let apple: CellSet[fruit] = fruit{apple_line}              // a whole list: all its steps at once
```

Asking an encoder for a label gives an encoding, not a cell set, because an encoding belongs to no volume:

```
let red_encoding: Encoding = words{"red"}
let red: CellSet[fruit] = fruit{red_encoding}
```

The same encoding can be used with any number of volumes, or none. Braces after a volume may mix indexes and encodings:
`fruit{words{"red"}, 64}`.

**Note.** A list of encodings turned into one cell set means "all at once". When a list is fed to a volume over time,
it means "one step after another". The two meanings must stay distinct.

## 6.4 Labels and indexes

**In progress, built as proposed.** An encoder declares the labels it knows, written as text and split the same way its
input is:

```
const words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow")
const names: Encoder = Encoder(split: "word", cells: 4, labels: "apple cherry lemon")
const characters: Encoder = Encoder(split: "character", cells: 1, labels: "abcdefghijklmnopqrstuvwxyz ")
```

- **`split`** says how input is cut into steps: `"word"` (separated by white space) or `"character"`.
- **`cells`** is how many indexes each label has.
- **Label k gets its own block of indexes**, in the order the labels are written: from (k - 1) × cells + 1 to
  k × cells. So `names{"lemon"}` is {9, 10, 11, 12}. No two labels share an index.
- **The width** (the highest index used) is the number of labels times `cells`, known before anything runs.
- **A label the encoder doesn't know is a problem**, reported before running when the text is constant, and when it is
  encoded otherwise.

*Why declared labels.* Values are immutable (chapter 4), so an encoder can't hand out new indexes as it meets new words:
that would change it. Its width must be known before running (6.1). And indexes chosen by hashing would let different
words share cells without anyone having chosen it. Declared labels make every choice visible.

**In progress:** an encoder for open input, which takes labels it was never told and has a declared width; how such an
encoder chooses indexes, and whether its overlaps are reported; codes in which similar labels share cells.

## 6.5 Encodings in a space

**In progress, built as proposed.** A space's points hold several cells each (chapter 13). An encoder whose labels are
a space's palette writes text into the space, one step to a point:

```
const alphabet: Text = "abcdefghijklmnopqrstuvwxyz "
const characters: Encoder = Encoder(split: "character", cells: 1, labels: alphabet)
let page: Space = Space(shape: [16, 3], palette: Palette(alphabet), density: 0 to 1)

let word_apple: CellSet[page] = page.lay(characters.encode("apple"), 1, 1)   // "apple" along the first row
```

`space.lay(encodings, x, y, ...)` lays the first step at the point given, and each next step at the next point along the
first dimension. Each encoding's indexes are the cells it uses at its point. Laying past the edge of the space, or with
an index beyond the capacity, is a problem. The encoder still knows nothing of spaces, and the space nothing of encoders:
`lay` only puts encodings at points.

**In progress:** the spelling of `lay`; laying along other dimensions, and wrapping onto the next row.
