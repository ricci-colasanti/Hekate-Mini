# Hekate Toy — README

A minimal microsimulation engine in Go + Lua, written for teaching. Read a CSV population, mutate it in Lua, write it back. Nothing else.

This repo contains five documents. Start here, then follow the links.

---

## What this is

A stripped-down version of a larger "Hekate" microsimulation engine. Everything is hardcoded: the input filename, the output filename, and the Lua script. The goal is to make the essential shape of the engine legible in a single file you can read in fifteen minutes.

The engine does four things:

1. Reads `population.csv` into memory as `[]map[string]interface{}`
2. Exposes that data to an embedded Lua VM as a table of tables
3. Runs the script's `transition(population, params)` function
4. Writes the (mutated) population back to `output.csv`

Ages everyone who is `alive == true` by one year. That's the whole demo.

---

## The five documents

| File | What it's for |
|---|---|
| **`README.md`** (this file) | Orientation. What the code does, how to run it, what to read next. |
| **[`GoLua.md`](./GoLua.md)** | The fully annotated source. Every line of `main.go` explained, with Python comparisons throughout and a long prose section on how the Go↔Lua bridge actually works (two VMs, the value stack, type assertions, why `int` becomes `float64`). Read this if you want to understand *the code*. |
| **[`GoTutorial.md`](./GoTutorial.md)** | A Go tutorial for Python programmers. Covers only the Go you need to read and modify this code: modules, slices vs maps, `interface{}`, type switches, errors-as-values, and the gopher-lua stack discipline. Read this if you want to understand *the language*. |
| **[`Lua.md`](./Lua.md)** | The minimum Lua you need to write and modify the model scripts inside a Hekate YAML file. Tables, `if`, `for … ipairs`, functions, and the handful of operators you'll actually use. Read this if you want to write *the model*. |
| **[`LLM_PROMPT.md`](./LLM_PROMPT.md)** | A handoff document to paste into an LLM. Contains the full source, the data-flow diagram, the gopher-lua API reference, and a list of known limitations (deliberate, for teaching). Use this to ask questions about the code. |

**Reading order depends on what you want:**

- **New to Go, want to understand the code:** `GO.md` → `GoLua.md` → run the demo.
- **Know Go, want the shape of the engine fast:** `GoLua.md` → run the demo.
- **Want to write models, not touch Go:** `Lua.md` → edit the script in `main.go` → run.
- **Want to ask an LLM questions:** paste `LLM_PROMPT.md` (and, if the question is about the model script, `Lua.md`) as the system prompt, ask away. It assumes you've read the other documents but doesn't require it.
- **Just want to see it work:** quickstart below.

---

## Quickstart

### Prerequisites

Go 1.18 or later. Check with:

```bash
go version
```

If Go isn't installed, get it from [go.dev/dl](https://go.dev/dl/).

### Run it

```bash
mkdir hekate-demo && cd hekate-demo
go mod init hekate-demo
```

Save `main.go` (from `GoLua.md` or `LLM_PROMPT.md` section 2) and `population.csv` (below) into this directory, then:

```bash
go mod tidy
go run .
```

You should see:

```
Loaded 3 people
Done.
```

And a new file, `output.csv`, next to your input.

### Input

`population.csv`:

```csv
id,age,sex,alive
1,25,F,true
2,30,M,true
3,45,F,false
```

### Output

`output.csv`:

```csv
id,age,sex,alive
1,26,F,true
2,31,M,true
3,45,F,false
```

Person 3 does not age, because `alive` is `false`.

---

## How it works, in one picture

```
population.csv
     │ loadCSV + parseCell
     ▼
[]map[string]interface{}              (Go)
     │ goToLua + RawSetString + Append
     ▼
Lua table of tables                  (Lua, 1-indexed, all numbers float64)
     │ DoString + CallByParam
     ▼
Same Lua table, mutated in place
     │ Get(-1) + luaToPopulation + luaToGo
     ▼
[]map[string]interface{}              (Go; numbers now float64)
     │ saveCSV + formatValue
     ▼
output.csv
```

The interesting part is the two conversion functions, `goToLua` and `luaToGo`. They bridge between Go's statically-typed world and Lua's dynamically-typed, float-only, 1-indexed world. The bridge is **lossy** (ints become float64) and **flat** (no nested tables). Everything else is CSV plumbing.

Full prose explanation of the bridge is in `GoLua.md` — the long section after the annotated code, titled "The Go↔Lua interface, in prose."

---

## Where the model lives

In the real Hekate, the Lua model lives in a YAML config file. In this toy version, the YAML is gone and the script is a Go constant at the top of `main.go`:

```go
const (
    inputFile  = "population.csv"
    outputFile = "output.csv"
    script     = `
function transition(population, params)
  for _, person in ipairs(population) do
    if person.alive == true then
      person.age = person.age + 1
    end
  end
  return population
end
`
)
```

To change the model, edit the string between the backticks. To learn how to write it, read `Lua.md`. To understand why the string has to be there at all, read `GoLua.md` sections on `runLua` and the Go↔Lua bridge.

---

## Things that will bite you

These are deliberate in the demo, not bugs. `LLM_PROMPT.md` documents each one.

- **No error handling.** Every `os.Open`, `csv.ReadAll`, `DoString`, etc. discards its error with `_`. Missing files and malformed CSV will panic or produce nonsense.
- **Output row order is not deterministic.** Go map iteration is randomized, and `saveCSV` doesn't sort. Run twice, get different row order. The full Hekate sorts by ID; this demo doesn't.
- **All numbers become float64.** A Go `int(25)` goes into Lua as `25.0` and comes back as `float64(25)`. `formatValue` uses `strconv.FormatFloat(x, 'f', -1, 64)` so `26.0` prints as `"26"` not `"26.000000"` — but the underlying Go type has changed.
- **The population length must not change.** If the Lua script adds or removes people, the demo silently loses or ignores them. The full Hekate checks.
- **Nested tables are not round-tripped.** `goToLua` and `luaToGo` handle only scalars. If you put a list or sub-dict into a person, it becomes `nil`.
- **`params` is always empty.** The signature takes it; the demo never populates it.
- **New columns made in Lua don't reach the CSV.** `saveCSV` writes only the columns that came from the input header. A field like `person.category = "adult"` exists in Lua and vanishes at the boundary.

Do not "fix" these unless you want to extend the demo. They are load-bearing for the teaching goal.

---

## What's next

Once you've read `GoLua.md` and run the demo, four exercises will teach you the code better than reading it:

1. **Sort before saving.** Import `"sort"` and sort `population` by the `id` column before `saveCSV`. This is what the full Hekate did to guarantee deterministic output.
2. **Count in Go, not Lua.** Before calling `runLua`, count how many people have `alive == true` and print it. This exercises `for ... range` over a slice and type assertions on map values.
3. **Break the bridge deliberately.** Change `goToLua` to return `lua.LNil` for `int` values. Watch the Lua script fail to age anyone. Then fix it. This will teach you the conversion layer better than any prose can.
4. **Add a Lua-only rule.** In the script string, add a branch that categorises people by age (`person.category = "child"` etc.). Run it and notice the column doesn't appear in the output CSV — then open `saveCSV` and work out why. This teaches the difference between the Lua table and the CSV schema.

When you're ready to ask questions — about the code, about Go, about Lua, about the bridge — paste `LLM_PROMPT.md` into an LLM and ask away. If your question is about the model script itself, also paste `Lua.md`. Both are written to be authoritative.

---

## Links

- **[`GoLua.md`](./GoLua.md)** — Fully annotated source, with prose explanation of the Lua bridge
- **[`GoTutorial.md`](./GoTutorial.md)** — Go tutorial for Python programmers
- **[`Lua.md`](./Lua.md)** — Minimum Lua for writing Hekate models
- **[`LLM_PROMPT.md`](./LLM_PROMPT.md)** — Handoff document for LLM-assisted Q&A

---

## External learning resources

- **[W3Schools Go Tutorial](https://www.w3schools.com/go/index.php)** — a general introduction to Go. Useful if you want a broader tour of the language beyond what this demo uses.

---

## A note on scope

The original full Hekate is much larger; this demo deliberately omits iterations, models, validation, statistical functions, deterministic RNG, streaming, datafiles, lookups, and path sandboxing. We will get to them. The point of this repo is to teach the *shape* of the engine — the CSV → Go → Lua → Go → CSV round trip — not to be a production engine.
