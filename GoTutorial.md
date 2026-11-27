Here is a focused Go tutorial for a Python programmer, built specifically around the Hekate demo you already have working. The goal is not to teach all of Go, but to give you enough to read, modify, and extend *that specific code* with confidence.

---

## 1. Setup: no virtualenvs, just a module

Python has `venv`, `pip`, `requirements.txt`, and often a `pyproject.toml`. Go collapses this. You create a directory, run `go mod init <name>`, and Go tracks dependencies in `go.mod` (and `go.sum` for checksums) .

```bash
mkdir hekate-demo && cd hekate-demo
go mod init hekate-demo
go mod tidy   # reads your imports, adds what's missing, removes what's unused
```

There is no `activate` step. `go run .` compiles and runs. `go build` produces a single binary you can copy anywhere — no interpreter needed .

**The mental shift:** Python manages environments; Go manages modules. You don't "enter" a project; the directory *is* the project.

---

## 2. The shape of every Go file

Every Go file starts with a `package` declaration. For executables, it must be `package main`, and exactly one function called `main()` is the entry point .

```go
package main

import (
    "fmt"
    "encoding/csv"
)

func main() {
    fmt.Println("hello")
}
```

Python's equivalent `if __name__ == "__main__":` is baked into the language here. `main` is not a convention; it's a compiler requirement.

---

## 3. Variables: `var`, `:=`, and the type after the name

Python infers everything at runtime. Go checks types at compile time and often wants them explicit .

```go
var name string = "Gopher"   // explicit type, like Python's type hint but enforced
age := 25                     // := declares AND infers type (int)
```

Two rules that will bite you:
1. `:=` only works when *at least one variable on the left is new*. Reassigning an existing variable uses `=`.
2. You cannot declare a variable and not use it. Go refuses to compile. (Use `_` to discard.)

In your Hekate code, `population, columns := loadCSV(inputFile)` declares two new variables from a function returning two values. Later, `population = runLua(...)` uses `=` because `population` already exists.

---

## 4. Data structures: the Python dictionary is a `map`

Your code uses `map[string]interface{}` constantly. Here's the translation :

| Python | Go | Notes |
|---|---|---|
| `list` | slice `[]T` | Dynamic, growable with `append` |
| `dict` | `map[K]V` | Keys and values typed at compile time |
| `None` | `nil` | No value |
| `Any` | `interface{}` or `any` | The "anything" escape hatch |

A **slice** is what you append to. Crucially, `append` returns a *new* slice, so you must reassign:

```go
population = append(population, person)   // correct
// population.append(person)              // does not exist
```

Forgetting the reassignment is a classic Python-to-Go bug: the append happens, but your variable still points at the old, shorter slice.

A **map** is a dict, but Go requires you to declare what types go in it. `map[string]interface{}` means "keys are strings, values can be anything." You read a value out and then must use a type switch to find out what it actually is — that's what `goToLua` and `formatValue` do in your code.

---

## 5. Functions: types after names, multiple returns

Go functions put the parameter type *after* the parameter name, and the return type after the parameter list :

```go
func loadCSV(filename string) ([]map[string]interface{}, []string) {
    // ...
    return population, header
}
```

Read it as: "`loadCSV` takes one `string` and returns a `[]map[string]interface{}` and a `[]string`."

Multiple return values are native — no tuple wrapping needed. Python's `return population, header` is conceptually identical.

---

## 6. Loops: `for` does everything

Go has no `while` keyword. `for` with a condition *is* the while loop .

```go
// Standard for
for i := 0; i < 10; i++ { ... }

// While-style
for sum < 10 { ... }

// Range over a slice — like Python's enumerate()
for i, person := range population { ... }

// Range with index discarded — like `for person in population:`
for _, person := range population { ... }
```

The `range` keyword is what you'll use most. Over a slice it gives `(index, value)`. Over a map it gives `(key, value)` — but **map iteration order is randomized in Go**, deliberately. Python's dicts preserve insertion order; Go maps do not. Your `saveCSV` doesn't sort, so the output row order will vary between runs. (The original full Hekate sorted by ID for exactly this reason.)

---

## 7. Errors are values, not exceptions

This is the biggest philosophical difference. Go has no `try`/`except`. Functions that can fail return an `error` as an extra return value .

```go
records, err := csv.NewReader(f).ReadAll()
if err != nil {
    // handle it
}
```

Your reduced Hekate ignores errors with `_`:

```go
records, _ := csv.NewReader(f).ReadAll()
```

That's fine for a demo, but understand what you're discarding: file-not-found, malformed CSV, permission errors — all silently proceed and likely cause a panic later. The full Hekate checked every error because it needed to report *what* failed.

The `if x, err := f(); err == nil { ... }` pattern you see in `parseCell` is Go's way of scoping `err` to the if-block only.

---

## 8. Pointers: just enough to read `*lua.LState`

Go has pointers, but no pointer arithmetic. You'll see `*lua.LState` in the Lua code. Read `*T` as "a reference to a T" — it's closer to Python's object references than to C pointers, but Go makes the indirection visible.

When you call `lua.NewState()`, it returns an `*lua.LState` — a handle to the Lua VM. You pass that handle to every gopher-lua function. You don't need to dereference it yourself; Go handles that automatically when you call methods on it.

---

## 9. The Lua bridge: values, stacks, and type assertions

This is the part with no Python equivalent, so it deserves its own section.

### Why a bridge at all?

You are running **two separate runtimes**. Go's garbage collector knows nothing about Lua tables. Lua's collector knows nothing about Go maps. Data crossing the boundary is **copied**, not shared.

### The conversion functions

`goToLua` and `luaToGo` are type switches — Go's way of inspecting what concrete type is hiding behind an `interface{}` :

```go
switch x := v.(type) {
case int:
    return lua.LNumber(x)
case string:
    return lua.LString(x)
}
```

This is the only way to recover the real type from an `interface{}`. Python's `isinstance()` chain is the same idea, but Python's is dynamic and forgiving; Go's type switch is a compile-time-checked construct that **panics** if a type assertion fails and you don't use the `, ok` form.

### The stack

gopher-lua mirrors the C Lua API: every operation that produces a value pushes it onto the VM's internal **stack**. You retrieve values by index from the top .

```go
L.CallByParam(...)        // pushes the return value onto the stack
returned := L.Get(-1)     // read top of stack
L.Pop(1)                  // remove it
```

If you forget the `Pop`, the stack grows every call and eventually overflows. This is why your code explicitly pops after reading.

### Why `int` becomes `float64`

Lua has exactly one numeric type: a 64-bit float (in gopher-lua) . A Go `int(25)` goes in as `LNumber(25.0)` and comes back as `float64(25.0)`. There is no way to recover "was an int" from the Lua side. That's why `formatValue` uses `strconv.FormatFloat(x, 'f', -1, 64)` — the `-1` says "shortest representation that round-trips," so `26.0` prints as `"26"` not `"26.000000"`.

---

## 10. Reading your Hekate code with this knowledge

Now the pieces should connect:

- `loadCSV` returns `([]map[string]interface{}, []string)` — a list of dicts and the column names.
- `runLua` converts each `map` to an `lua.LTable`, runs the script, calls `transition`, and converts the returned table back.
- `saveCSV` writes the maps back out, using `formatValue` to turn `float64` ages back into clean integer strings.
- The `id,age,sex,alive` header is preserved because `columns` is passed through untouched.

---

## 11. What to try next

To solidify this, make these three small changes to the working code:

1. **Add a `while`-style loop.** Count how many people have `alive == true` in Go *before* calling Lua, and print it. (Hint: `for _, p := range population { if p["alive"] == true { count++ } }`.)
2. **Sort before saving.** Import `"sort"` and sort `population` by the `id` column before `saveCSV`. This is what the full Hekate did to guarantee deterministic output.
3. **Break the Lua bridge deliberately.** Change `goToLua` to return `lua.LNil` for `int` values. Watch the Lua script fail to age anyone. Then fix it. This will teach you the conversion layer better than reading about it.

The Go tour at `go.dev/tour` is the standard next step, but for *this* codebase, those three exercises are more targeted.
