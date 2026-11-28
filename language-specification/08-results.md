# 8 · Asking the substrate: results

**Status: In progress.** The rule for when a result is returned, and the name `Result`, are stable. The fields of a
result and the shapes it can take are proposals.

## 8.1 When a result is returned

**Stable.** What an operation returns depends on what it did:

| Operation | Returns |
|---|---|
| Asking a volume (`complete`, `touch`, and others to come) | a `Result[V]` |
| Writing structure | an `Assembly[V]` |
| Reading a volume's activity or heat | a `CellSet[V]` or a `Heat[V]` |
| Cell set operators | a `CellSet[V]` |
| Construction and arithmetic | plain values |

Only operations that ask the substrate can be uncertain (find one answer, several equally good answers, part of one,
or nothing), so only they return a result. Everything else returns plain values. The type always shows which.

## 8.2 The primitives that ask

**In progress.**

- **`complete`**: given a cue, return the whole that the cue completes to. Rivals compete; the better supported wins;
  a true tie is held.
- **`touch`**: given a cue, return every assembly the cue reaches, ranked by how much of each it covers. Nothing
  competes, so touch produces no ties.

Others (stepping along transitions, letting activity settle) are expected and not yet specified.

**As built (the smallest engine that keeps heat honest, at the level of assemblies).** A cue is a cell set, and an
assembly's **support** is a count: how many of the cue's cells it accounts for (the system contract's CAP-2 and CON-6).

- `complete` runs contests. The rivals are the assemblies that claim the same cue cells. The best supported wins and
  completes; fixed structure always wins over structure that isn't (chapter 7.4); one more cell is enough. Where the
  best are equal, none is taken: the tie is held, and the cells they claim are **contested**. An assembly that is part
  of the others in a tie (what they share) settles at that more general level, as in the example below. Each contest
  settles cue cells, and the next is over what is left. Cue cells no assembly accounts for are **unexplained**.
- Assemblies written with the same cells say the same thing, and count as one answer.
- `touch` gives every assembly the cue reaches, ranked by how much of each it covers. Nothing competes.
- Asking only reads: the volume's structure is exactly as it was, and the result says which version answered.

## 8.3 What a result holds

**In progress.** The proposal:

- **candidates:** each a cell set, the assembly it completed to, and how well it fitted (the name "candidate" is a
  placeholder);
- **heat:** a `Heat[V]` (chapter 9);
- **ties:** candidates that were equally supported and held open;
- **cue:** what was asked;
- **sources:** where everything involved came from;
- **version:** which version of the substrate answered.

```
let words: Encoder = Encoder(split: "word", cells: 1, labels: "apple red sweet cherry sour lemon yellow")
let fruit: Volume = Volume(size: 64, density: 2% to 10%)

let apple: Assembly[fruit] = write fruit using words <"apple", "red", "sweet">
let cherry: Assembly[fruit] = write fruit using words <"cherry", "red", "sour">

let apple_completion: Result[fruit] = complete(fruit, fruit{words{"apple"}})
//    candidates   apple           1 of 3 given, 2 recalled
//    heat         none
//    ties         none

let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
//    candidates   apple, cherry   1 of 3 each
//    ties         apple | cherry
//    heat         contested: "red"

let banana_completion: Result[fruit] = complete(fruit, fruit{words{"banana"}})
//    candidates   none
//    heat         unexplained: "banana"

let red_touch: Result[fruit] = touch(fruit, fruit{words{"red"}})
//    candidates   apple, cherry   each touched 1 of 3
//    ties         none
```

### Results at more than one level

**In progress.** When structure includes abstractions and compositions, one cue can settle at a general level while
staying open at a specific one. With `red_things` (what apple and cherry share) in the volume:

```
let red_completion: Result[fruit] = complete(fruit, fruit{words{"red"}})
//    settled      red_things             3 of 3
//    tied         apple | cherry          1 of 3 each
//    reached      fruit_pair              through both
```

In plain words: "it is one of the red things, but I can't tell which." A flat list of candidates cannot say that, so the
result design is expected to report what settled at the general level and what is still open at the specific level.
How a program then picks the best-supported candidate (written `reading.best` in chapter 7) depends on this design.

*Note.* In this example neither apple nor cherry is fixed. An earlier version marked apple `fixed`, but fixed structure
always wins where it applies (chapter 7.4), so apple would have completed rather than tied.

**As built.** A result has these fields:

| Field | Type | Holds |
|---|---|---|
| `.cells` | `CellSet[V]` | every cell of what completed (for touch, of what was reached) |
| `.candidates` | `List[Assembly[V]]` | what completed, in the order it settled; for touch, everything reached, ranked |
| `.ties` | `List[Assembly[V]]` | every rival held open in a tie |
| `.settled` | `Bool` | whether something completed and nothing was held open |
| `.heat` | `Heat[V]` | the heat left over (chapter 9) |
| `.cue` | `CellSet[V]` | what was asked |
| `.version` | `Int` | the version of the volume's structure that answered |

A result shows itself in a line: `settled red_things (1 given, 0 recalled); tied: apple | cherry (1 cell each); heat:
contested at fruit{2}`. Not built yet: `.best`, groups of ties as separate values, and `match` (8.5).

## 8.4 Results cannot be ignored

**Stable.** A result must be used: stored, returned, passed on or examined. Discarding one silently is an error. When a
function builds its answer from several results, their heat and ties carry through into what it returns.

**As built:** a result kept in a `let` inside a function and never used again is an error. At the top of a file, a
result stored in a `let` is kept with the program's values, where the tools show it, so storing it counts as using it.
Carrying heat and ties through what a function builds from several results is not checked yet.

## 8.5 Acting on the shape of a result

**In progress.** The proposal is a `match` that must handle every shape a result can take, so a tie can never be
forgotten:

```
match red_completion {
   settled(answer)       => ...,
   tied(first, second)   => ...,
   incomplete(answer)    => ...,
   nothing               => ...,
}
```
