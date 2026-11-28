# 13 · Space

**Status: In progress, with its core decided.** Spaces as their own type, their shape, capacity and density, and
palettes were decided by the owner on 2026-11-28 (13.3 to 13.6); their meaning is stable and their spelling provisional,
as everywhere. The rest of the chapter is theoretical. It is in the specification because the research behind AMP gives
space a strong precedent, and because it shapes the language: how a program can be seen thinking, and how AMP takes in
and gives back things laid out in space (pages, images, models).

## 13.1 Why space

In the research, associative memory learned to carry out whole procedures (long multiplication, from one cue, with no
controller), and much of what made that possible was **space**. Work was written at places, as on a page. A focus read,
wrote and moved over those places. The places a procedure used were relative to where it started, not fixed values. It
is the idea of a Turing machine, a machine reading and writing a tape as it moves along it, with the tape made into a
grid.

Two lessons came with it.

- **It worked.** Content bound to places, read by a moving focus, was what let the memory hold its working, carry values
  from step to step, and run a procedure to the end.
- **The places lived in the code.** The grid, its coordinates, and the arithmetic of moving across it ("one place to the
  left", "the row below") were worked out by the program around the memory, not by the memory. The memory held "this is
  at that place"; how places related to each other was outside it. And because relations were held as exact positions,
  something learned on one layout could not be reached on a different layout of the same kind of thing.

So space is valuable, and the language needs to give it a home inside the substrate, in a way that does not hand the
thinking back to code.

## 13.2 What and where meet in assemblies

**The picture.** The assemblies a volume holds can bind what things are together with where they are relative to each
other. A remembered thing carries its own layout: which part sits above, beside or a little further along from which.
What is learned about space lives where everything else learned lives: in assemblies, in volumes.

A space (below) is where things are laid out: the page, the grid, the scene. It holds content at points; what that
content means, and how its parts relate, is learned elsewhere.

## 13.3 Spaces

**Decided (2026-11-28).** Spatial memory has its own type, `Space`, separate from `Volume`.

A volume is schematic memory: a number of cells, with no shape, where sparse codes live and structure forms. A space is
spatial memory: points laid out in a shape, each holding a few cells, read and written by a focus. They share what makes
both of them memory (cells, and cell sets that pick cells in them) and differ in everything else, and they are expected
to grow apart further: a volume may one day be partitioned into regions with densities of their own, which is not
geometry, while a space will gain focus, moves and decoders. Kept as one type, those futures would fight.

*Why not a shaped volume.* An earlier draft of this chapter proposed a volume with a shape. But a shape promises
geometry (which cells neighbour which), and a volume's cells have none. And a space's density means something different
from a volume's (13.4). So a volume has no shape, and how a volume's cells are drawn on a screen is a matter for the
tools.

```
let page: Space = Space(shape: [80, 24], palette: letters, density: 0 to 1)   // a page of text
let grid: Space = Space(shape: [64, 64], capacity: 1, density: 0 to 1)       // a grid of points, each on or off
let bowl: Space = Space(shape: [6, 6, 3], capacity: 1, density: 0 to 1)      // a 3D space
```

A space is part of the substrate, like a volume: it is declared with `let`, never `const`, and it has exactly one name.

## 13.4 Points, capacity and density

**Decided (2026-11-28).**

- **Shape.** The number of points along each dimension, in any number of dimensions, counted from 1. The shape is the
  only geometry in AMP: which points are where, and which neighbour which.
- **Capacity.** Every point holds the same number of cells: the space's capacity. The cells at a point are the values
  it can hold (the letters of a page, the on and off of a grid), not positions: a point's cells have no geometry
  among themselves.
- **Density.** How many of a point's cells may be active at once, as a range of counts from where it rests to how far it
  may rise: `density: 0 to 1` is at most one value at each point, and none at rest, so a point can be blank. A space's
  density is a count because a point holds few cells and the count is exact.
- **Cells and indexes.** A space has points times capacity cells. They are numbered from 1, point by point: the cells
  of the first point, then the next. Points run along the first dimension fastest, so in a shape of `[80, 24]` the point
  after (80, 1) is (1, 2).

How much of a whole space is attended to at a moment is not the space's to say. It is a property of a **focus** (13.7),
which comes with the engine.

## 13.5 Palettes

**Decided (2026-11-28).** A palette says what each of a point's cells means. It is a value of the language, type
`Palette`, so that the meaning is written in the program, can be read by people and tools, and can be used in tests
(13.9).

```
const letters: Palette = Palette("abcdefghijklmnopqrstuvwxyz ")
let page: Space = Space(shape: [80, 24], palette: letters, density: 0 to 1)
```

- A palette made from text has one entry per character, in order, all different. Its first entry means a point's first
  cell. A palette is an ordinary value: it is immutable and can be a `const`.
- A space with a palette has one cell per entry, so its capacity is the palette's size and is not written again. A space
  without a palette states its capacity.
- A palette is the start of a decoder (13.8): it is how a space's content is read back out. Tools draw a space through
  its palette, so a page is seen as its text.

**In progress:** palettes of colours, and of symbols in colour.

## 13.6 Addressing

**Decided (2026-11-28), spelling provisional.**

```
let corner: CellSet[page] = page.at(1, 1)                          // the cells at one point: all of its capacity
let every_h: CellSet[page] = page.of("h")                          // the "h" cell of every point
let hi: CellSet[page] = page.at(1, 1) & page.of("h") + page.at(2, 1) & page.of("i")
```

- `space.at(x, y, ...)` gives the cells at one point, one coordinate per dimension.
- `space.of(value)` gives one cell of every point: the cell for a palette entry, written as text, or for a position
  within the capacity, written as an `Int` from 1. Where a point is and what it holds are separate, and the cell set
  operators put them together.
- Cell sets of spaces are `CellSet`s, with every operator of chapter 5. A cell set of a space and a cell set of a volume,
  or of another space, never mix.
- Indexes work as in a volume, by the numbering of 13.4: `page{1}` is the first cell of the first point.
- `space.lay(encodings, x, y, ...)` lays encodings along a row, one step to a point (chapter 6.5), so an encoder whose
  labels match the palette writes text onto a page.

## 13.7 The canvas never does the thinking

**Proposed rule.** A space provides **geometry and nothing else**: points, which points are neighbours, and what each
point can hold. It never reasons. In particular:

- **No coordinate arithmetic as reasoning.** "One point to the left" is not a calculation a program makes on the
  memory's behalf. A move is **structure**: a transition from one point to another, declared or learned (transitions are
  not yet in the language).
- **Relations live in assemblies.** What is learned about space ("below", "next to", "a little further along") is bound
  into assemblies with content, as relations, not stored as positions in the canvas.
- **A focus is a cell set.** Where attention is, in a space, is a cell set of that space like any other; moving it is the
  same kind of step as any other change of activity.

*Why:* this is the lesson of 13.1. Space handed to code becomes code doing the thinking; space given to the substrate as
geometry, with relations learned in structure, keeps the thinking where it can be seen and checked.

## 13.8 Seeing, and imagining

**The picture.** A space is the part of the substrate you can see. It works in both directions:

- **Perception.** An encoder lays something out in the space (a page of text, an image, a 3D model), and the rest of
  the substrate recognises it.
- **Imagination.** Structure completes, and the completion is drawn into the space. Cue "ripe" and the ripe apple
  appears; cue "unripe" and the green one does.

So neither volume is the puppet master: the connection runs both ways, and which way activity flows is the difference
between seeing and imagining.

The order of things is: the world, an encoder, a space, the rest of the substrate, and back out through a decoder. The
encoder and decoder sit at the edge and only convert; the space is inside, part of the substrate. A palette (13.5) is the
first part of a decoder the language has.

**A twin that runs.** When transitions join in, the structure does not only complete one picture: it steps from state to
state, and the space shows each one. An apple ripening from green to red, moment by moment, drawn in the space from what
the substrate has learned about apples. Simulation you can watch: a digital twin made of associative memory.

## 13.9 Understandability and testing

A space makes the substrate's work visible as it happens: a sum written out with its carries, a shape built up in
3D, a remembered layout coming back. Tools (AMT) draw spaces as grids, pages through their palettes, or 3D views.

It also makes testing concrete. A test can say what the space should look like after a cue, and a palette lets it say
so in the space's own terms:

```
test "unripe apples are green" {
   let unripe_apple: Result[fruit] = complete(fruit, fruit{words.encode("apple unripe")})
   expect table.activity == drawing_of_green_apple       // what the space should show
}
```

(How a completion in one volume is drawn into another depends on how volumes connect, which is not yet designed.)

## 13.10 Nearby points sharing cells

**Open, and worth trying.** If where a point is is held by that point alone, "the point below" and "two points below"
share nothing, and relations become exact. If points are encoded so that nearby points share cells (as a reading of a level can be
encoded as a band of cells, so nearby levels overlap), then "below", "a little to the left" and "somewhere further
along" overlap naturally. Relations would then be loose in the right way, which may be what lets something learned on
one layout reach a different layout of the same kind.

## 13.11 Open questions

- The spelling of `.at`, `.of` and `.lay`, and laying along other dimensions.
- Palettes of colours, and of symbols in colour.
- Whether a space holds activity more steadily than a volume (the tape's stability), and whether that is just a matter
  of its settings.
- Whether structure ever forms inside a space, or only activity is held there and structure lives in volumes. The
  owner's leaning is the second.
- How a space connects to volumes, which belongs with how volumes connect in general (chapter 14).
- Focus: how much of a space is attended to at a moment, and how it moves, which waits on transitions.
- How points should be encoded, single cells or overlapping ones (13.10).
