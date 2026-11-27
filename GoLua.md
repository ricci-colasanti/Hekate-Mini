# The Full, Heavily-Commented Code

---

## The Code

```go
// ============================================================================
// main.go — A minimal Hekate: read CSV → mutate in Lua → write CSV.
//
// For a Python programmer. Every Go construct is compared to its nearest
// Python cousin the first time it appears.
// ============================================================================

package main
```

> **`package main`** — Every Go file belongs to a package. `main` is special: it means "this package is an executable program, not a library." Python's equivalent is the `if __name__ == "__main__":` block, except in Go it's a declaration at the top of the file rather than a runtime check. A Go program *must* have exactly one package called `main` with a `func main()` in it.

```go
// An import block. Each string is a package path. Go's standard library
// packages have short paths ("fmt", "os"); third-party packages have a
// domain-qualified path ("github.com/yuin/gopher-lua"). Python equivalent:
//
//     import csv
//     import os
//     from github.yuin import gopher_lua  # (not real syntax, but same idea)
//
// The alias `lua` on the last line means "refer to this package as `lua`
// in the code below" — like Python's `import numpy as np`.
import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"

	lua "github.com/yuin/gopher-lua"
)
```

> **Why `encoding/csv` and not just `csv`?** Go's standard library is organised into nested packages. `csv` lives *inside* `encoding`, so its full import path is `encoding/csv`. Python's `csv` is top-level. The mental translation: `encoding/csv` ≈ `csv`, `strconv` ≈ a mix of `int()`/`float()`/`str()`, `fmt` ≈ `print()`/`f-string` formatting, `os` ≈ `os`.

```go
// Hardcoded config. `const` declares compile-time constants. A parenthesised
// block groups several of them — same as writing three separate `const`
// lines, just tidier.
//
// The backtick string (`...`) is a "raw string literal": no escape
// processing, and it can span multiple lines. Python's nearest equivalent
// is a triple-quoted string r"""...""". This is why the Lua source can be
// pasted in verbatim without escaping every newline.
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

> **`:=` vs `=`** — You'll see both. `=` assigns to a variable that already exists. `:=` *declares* a new variable and infers its type from the right-hand side. `x := 5` is Go for Python's `x = 5` (Python has no separate declaration step). The constants above use `=` because `const` already declares them.

```go
// func main() is the entry point. No arguments, no return value.
// Python: def main(): ... followed by `if __name__ == "__main__": main()`.
// Go calls it for you.
func main() {

	// 1. Read the CSV into memory.
	//
	// This line declares TWO new variables at once from a function that
	// returns TWO values. Go functions can return multiple values natively
	// (Python does this with tuples; Go does it without the tuple wrapper).
	//
	//     population, columns := loadCSV(inputFile)
	//
	// `population` has type []map[string]interface{} (explained below).
	// `columns`    has type []string.
	population, columns := loadCSV(inputFile)
	fmt.Printf("Loaded %d people\n", len(population))

	// 2 & 3. Hand the data to Lua and run the script.
	//
	// Note the reassignment: `population = runLua(...)` — using `=` not `:=`
	// because `population` already exists. Go will refuse to compile if you
	// use `:=` here ("no new variables on left side of :="). This is the
	// single most common compile error for newcomers.
	population = runLua(script, population)

	// 4. Write the result back out.
	saveCSV(outputFile, population, columns)
	fmt.Println("Done.")
}
```

> **`fmt.Printf` vs `fmt.Println`** — `Println` adds a newline and spaces its arguments, like Python's `print()`. `Printf` is printf-style: the `%d` is a format verb for an integer, and you must supply the matching argument. Python's nearest equivalents are `print(f"Loaded {len(population)} people")` (for the first) and `print("Done.")` (for the second). Go has no f-strings; `Printf` is the closest thing.

---

### `loadCSV` — reading the file

```go
// loadCSV reads a CSV file. First row is the header; each subsequent row
// becomes a map from column name to value. Types are inferred per cell.
//
// THE SIGNATURE, read aloud:
//   func loadCSV(filename string) ([]map[string]interface{}, []string)
//
//   "func"                     → this is a function
//   "loadCSV"                  → its name
//   "(filename string)"        → one parameter named filename, of type string
//   "(... , []string)"         → it returns TWO values:
//                                  []map[string]interface{}  (the population)
//                                  []string                  (the column names)
//
// In Python you'd write this as returning a tuple:
//     def load_csv(filename: str) -> tuple[list[dict], list[str]]:
// Go just lists the return types in parentheses. If there's only one
// return value, the parentheses are omitted.
func loadCSV(filename string) ([]map[string]interface{}, []string) {

	// os.Open returns (*os.File, error). The `_` is the "blank identifier":
	// it means "I'm deliberately ignoring this return value". In this demo
	// we ignore every error — in real code you'd check it.
	//
	// Python equivalent: `f = open(filename)`, but note Python raises on
	// failure while Go returns an error as a value. Go has no exceptions.
	f, _ := os.Open(filename)

	// `defer` schedules a call to run when the enclosing function returns —
	// however it returns (normally, or via a panic). This is Go's resource
	// cleanup idiom, the moral equivalent of Python's `with open(...) as f:`.
	// You will see `defer f.Close()` on virtually every file open in Go.
	defer f.Close()

	// csv.NewReader(f) wraps the file in a CSV reader. .ReadAll() slurps
	// every row into a [][]string — a slice of rows, each row being a slice
	// of cell strings. So `records` is [][]string:
	//
	//     records[0]    = []string{"id", "age", "sex", "alive"}   (header)
	//     records[1]    = []string{"1", "25", "F", "true"}
	//     records[2][3] = "true"   (row 2, column 3 — zero-indexed!)
	//
	// Python: records = list(csv.reader(f))
	records, _ := csv.NewReader(f).ReadAll()

	// Indexing. records[0] is the first row. Python: records[0]. Identical.
	header := records[0]

	// Declare a nil slice. This is the "zero value" for a slice type —
	// conceptually an empty list, but distinct from an empty-but-allocated
	// list. Python: population = None, except a nil slice is safe to
	// `append` to, whereas calling append on None in Python would fail.
	//
	// []map[string]interface{} — read it OUTSIDE-IN:
	//   "a slice of  maps  from string  to  interface{}"
//   [        ]  → slice (≈ Python list)
//      map[string]      → dict whose keys are strings
//                interface{} → whose values can be anything
//
	// So: a Python list of dicts, where each dict maps column-name → value,
	// and value can be int, float, bool, or string depending on the cell.
	var population []map[string]interface{}

	// `for ... range` over a slice. Each iteration binds two variables:
	// the index and the value. If you don't need one, use `_`.
	//
	//     for _, record := range records[1:] {
	//
	// records[1:] is a SLICE of records, skipping the first element —
	// exactly like Python's records[1:]. Same syntax, same meaning.
	//
	// `_` discards the index; `record` receives each row as []string.
	// Python: for record in records[1:]:
	for _, record := range records[1:] {

		// make() allocates a map. The second argument is a capacity hint
		// (how many entries to expect) — a performance hint, not a limit.
		// Python: person = {}
		person := make(map[string]interface{})

		// `for i, col := range header` — now we DO want the index, because
		// we use it to look up the matching cell in `record`.
		// Python: for i, col in enumerate(header):
		for i, col := range header {
			person[col] = parseCell(record[i])
		}

		// append() adds to a slice. It returns the (possibly reallocated)
		// slice, so you must reassign: `population = append(population, x)`.
		// Forgetting the reassignment is a classic Go bug — the append
		// happens but your variable still points at the old, shorter slice.
		// Python: population.append(person) — which mutates in place, no
		// reassignment needed. This is the one Python idiom that does NOT
		// carry over cleanly.
		population = append(population, person)
	}

	// Multiple return values, comma-separated. Python: return population, header
	return population, header
}
```

> **Why `interface{}`?** In Go, every variable has a fixed, known type at compile time — there's no "whatever type this happens to be" like Python's duck typing. `interface{}` (written `any` in Go 1.18+) is the escape hatch: the type that *any* value satisfies. A `map[string]interface{}` is the closest Go can get to a Python dict, where values can be mixed types. When you read a value out of it, you must use a **type switch** (see `goToLua`/`formatValue` below) to find out what it actually is.

```go
// parseCell guesses the type of a single cell.
//
// It takes a string (the raw CSV cell) and returns interface{} — i.e.
// "some value whose concrete type I'm not committing to." The caller stores
// it in a map[string]interface{} alongside values of other types.
//
// The signature reads: "func parseCell(raw string) interface{}"
//   parameter: raw, of type string
//   returns:   a single value of type interface{} (no parens, one value)
func parseCell(raw string) interface{} {

	// Empty string → nil. `nil` in Go is the absence-of-value, like Python's
	// None. Returning nil from an interface{}-returning function is fine —
	// nil fits in interface{}.
	if raw == "" {
		return nil
	}

	// Compare to string literals with ==. Note: Go's == on strings is
	// value equality (like Python), not identity. Good.
	if raw == "true" {
		return true
	}
	if raw == "false" {
		return false
	}

	// strconv.Atoi = "ASCII to integer." Returns (int, error).
	//
	//     if n, err := strconv.Atoi(raw); err == nil {
	//
	// This is the "if with init statement" form: `n, err := ...` runs
	// first; then `err == nil` is the actual condition. It keeps the
	// scope of n and err inside the if-block. Python equivalent:
	//
	//     try:
	//         n = int(raw); return n
	//     except ValueError:
	//         pass
	//
	// In Go, failure isn't an exception — it's a non-nil error return.
	// `err == nil` means "it worked."
	if n, err := strconv.Atoi(raw); err == nil {
		return n
	}

	// Same idea for float. ParseFloat returns (float64, error).
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f
	}

	// Fall through: treat it as a string. No `return` at the very end is
	// allowed only if there's an explicit return on every path — which
	// there is here.
	return raw
}
```

---

### `runLua` — the bridge

```go
// runLua creates a Lua state, pushes the population in as a table of
// person-tables, runs the script, calls transition(population, params),
// and converts the returned table back to Go.
//
// THE SIGNATURE, read aloud:
//   func runLua(script string, population []map[string]interface{})
//       []map[string]interface{}
//
//   parameters: script (string), population ([]map[string]interface{})
//   returns:    []map[string]interface{}  — the same type it took in
//
// In Python:
//   def run_lua(script: str, population: list[dict]) -> list[dict]:
func runLua(script string, population []map[string]interface{}) []map[string]interface{} {

	// L is the Lua VM. NewState() creates it. It's a pointer (*lua.LState),
	// but you rarely need to think about that in Go — you just pass L
	// around to every gopher-lua function.
	//
	// Python analogy: this is like creating a subprocess or an embedded
	// interpreter object, not like importing a module. The Lua VM has its
	// own memory, its own globals, its own garbage collector — completely
	// separate from Go's.
	L := lua.NewState()
	defer L.Close() // free the VM when we return

	// ---- Convert Go population → Lua table of tables ----
	//
	// L.NewTable() creates a new, empty Lua table. A Lua table is the ONE
	// data structure in Lua — it serves as both array and dict (hash).
	// Python analogy: it's both list and dict rolled into one, chosen
	// dynamically by what kind of keys you put in it.
	popTable := L.NewTable()

	// Same `for ... range` over a slice as before. We discard the index
	// with `_` because we only need each person.
	for _, person := range population {

		// Create a fresh Lua table for this one person.
		personTable := L.NewTable()

		// `for k, v := range person` iterates a MAP. Unlike slices, map
		// iteration order is RANDOM in Go (deliberately — it prevents code
		// that depends on order from working). Python: for k, v in person.items():
		//
		// Here k is the column name (string), v is the cell value
		// (interface{}, so possibly int/float/bool/string/nil).
		for k, v := range person {

			// RawSetString sets personTable[k] = <converted v>.
			// "Raw" means "bypass metamethods" — Lua tables can have
			// __index/__newindex hooks; RawSetString skips them, which is
			// what you want for bulk conversion.
			//
			// goToLua(L, v) is the type-conversion function (below).
			personTable.RawSetString(k, goToLua(L, v))
		}

		// Append the person table to the population table at index 1, 2, 3...
		// Lua arrays are 1-indexed, unlike Go and Python which are 0-indexed.
		// gopher-lua's Append() handles that for you: first Append → index 1.
		popTable.Append(personTable)
	}

	// Run the script. DoString compiles and executes the source. This is
	// what defines the `transition` global in the Lua VM.
	//
	// In Python you'd be looking at exec(script) or a similar dynamic
	// evaluation. Here it genuinely compiles Lua bytecode and runs it.
	L.DoString(script)

	// Look up the global named "transition". The script should have defined
	// it as a function. GetGlobal returns an lua.LValue — a Go interface
	// with several concrete implementations (LNumber, LString, LTable,
	// LFunction, ...).
	fn := L.GetGlobal("transition")

	// Create an empty Lua table to serve as `params`. The script's
	// transition(population, params) signature requires it, even though
	// this demo ignores params.
	params := L.NewTable()

	// Call transition(popTable, params). CallByParam is gopher-lua's
	// "call a Lua function from Go" API.
	//
	//     L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}, popTable, params)
	//
	//   lua.P{...}  → a small struct describing the call:
	//       Fn:      the function value to call
	//       NRet:    1   ← expect exactly 1 return value
	//       Protect: true ← catch errors as Go errors rather than panics
	//   popTable, params → the arguments, in order
	//
	// The return value(s) are pushed onto the Lua VM's STACK, not returned
	// directly. See the next lines.
	L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}, popTable, params)

	// After the call, the stack top is the single return value.
	//
	//   L.Get(-1)  → read the value at stack position -1 (top of stack).
	//                Negative indices count from the top, like Lua.
	//   .(*lua.LTable) → TYPE ASSERTION: "trust me, this is a *lua.LTable;
	//                panic if it isn't." In a demo that's fine; production
	//                code would use a checked form:
	//                    tbl, ok := L.Get(-1).(*lua.LTable)
	//                    if !ok { return error }
	//                The `ok` pattern is Python's isinstance() in Go idiom.
	returned := L.Get(-1).(*lua.LTable)

	// Pop the return value off the stack. gopher-lua requires you to
	// clean up after yourself: CallByParam pushed 1 value, so you Pop(1).
	// If you don't, the stack grows every call and eventually overflows.
	// Think of the stack like a Python list used as a return channel:
	//     stack = []
	//     call(...); stack.append(result)
	//     returned = stack[-1]
	//     stack.pop()
	L.Pop(1)

	// Walk the returned Lua table back into a Go slice of maps.
	return luaToPopulation(returned)
}
```

> **The crucial thing to understand:** `runLua` does *not* use the return value of `L.CallByParam` directly. The Lua function's return value goes onto the **Lua VM's own stack**, and you retrieve it with `L.Get(-1)`. This is because gopher-lua mirrors the C Lua API, where every operation pushes/pops values on a stack — Go can't return "however many values the Lua function returned" as a Go return type, so the stack is the channel. Every gopher-lua call that produces a value leaves it on the stack, and you're responsible for popping it.

---

### The two conversion functions

```go
// goToLua converts one Go value to its Lua equivalent.
//
// Signature: func goToLua(L *lua.LState, v interface{}) lua.LValue
//   L: the Lua VM (needed because creating tables requires it)
//   v: the Go value to convert — any type at all
//   returns: lua.LValue, the common interface all Lua values implement
//
// This is a TYPE SWITCH — Go's switch on dynamic type. It is the *only*
// way to find out what concrete type a value of interface{} actually is.
// Python's closest is:
//
//     if isinstance(v, bool):   return lua.LBool(v)
//     elif isinstance(v, int):  return lua.LNumber(v)
//     ...
//
// Note: the syntax is `switch x := v.(type)` — "switch on v's dynamic
// type, binding the unboxed value to x."
func goToLua(L *lua.LState, v interface{}) lua.LValue {
	switch x := v.(type) {
	case nil:
		// Lua's absence-of-value is also called nil. Map directly.
		return lua.LNil

	case bool:
		// x here is a real Go bool, not an interface. Return the Lua
		// boolean wrapper.
		return lua.LBool(x)

	case int:
		// Everything numeric in Lua is float64. So a Go int becomes an
		// LNumber. There is no LInt in Lua. This is why age 25 → 25.0 in
		// Lua, and why you must format carefully on the way back out
		// (see formatValue).
		return lua.LNumber(x)

	case float64:
		return lua.LNumber(x)

	case string:
		return lua.LString(x)

	default:
		// Any type we didn't anticipate (slices, maps, structs...).
		// The minimal demo doesn't need to handle these, so it returns nil.
		// Real Hekate has cases for nested tables.
		return lua.LNil
	}
}

// luaToPopulation walks a Lua table of person-tables back into a Go slice.
//
// Signature: func luaToPopulation(tbl *lua.LTable) []map[string]interface{}
//   parameter: tbl, the Lua table returned by transition()
//   returns:   the population as a Go slice of dicts
func luaToPopulation(tbl *lua.LTable) []map[string]interface{} {
	var population []map[string]interface{}

	// tbl.Len() returns the array-part length of the Lua table (how many
	// consecutive integer keys 1..N it has). Lua tables can ALSO have
	// string keys alongside integer keys; Len() only counts the integers.
	//
	// Loop from 1 to N inclusive. Lua arrays start at 1, so this is NOT
	// an off-by-one bug — it's the Lua convention.
	for i := 1; i <= tbl.Len(); i++ {

		// RawGetInt(i) reads index i from the table, as an lua.LValue.
		// Type-assert it to *lua.LTable because each person must be a
		// table. (Unchecked assertion; a demo can afford to panic.)
		personTable := tbl.RawGetInt(i).(*lua.LTable)

		// Build the Go map for this person.
		person := make(map[string]interface{})

		// ForEach iterates all key-value pairs of a Lua table. We care
		// only about string keys (column names); anything else is noise.
		//
		// The argument is a FUNCTION LITERAL — an inline anonymous function.
		// Python: person_table.for_each(lambda k, v: person.setdefault(k.string(), lua_to_go(v)))
		//
		// In Go, function literals are written `func(args) { body }`.
		// There's no lambda keyword; `func` does both jobs.
		personTable.ForEach(func(k, v lua.LValue) {

			// k is a lua.LValue. Check its dynamic type with .Type(), which
			// returns an lua.LValueType enum (LTNil, LTBool, LTNumber,
			// LTString, LTTable, ...). Compare to lua.LTString.
			if k.Type() == lua.LTString {
				person[k.String()] = luaToGo(v)
			}
		})

		population = append(population, person)
	}

	return population
}

// luaToGo converts one Lua value back to Go.
//
// This is the inverse of goToLua, but it CANNOT recover the original Go
// type exactly — Lua only has float64 for all numbers, so an int that went
// in as 25 comes back as float64(25). Formatting happens in formatValue.
func luaToGo(v lua.LValue) interface{} {
	switch v.Type() {
	case lua.LTNil:
		return nil

	case lua.LTBool:
		// v.(lua.LBool) is a type assertion. Then bool(...) converts the
		// named Lua type to a plain Go bool. In Python terms, this is
		// like `bool(v.value)` after unwrapping a wrapper object.
		return bool(v.(lua.LBool))

	case lua.LTNumber:
		return float64(v.(lua.LNumber))

	case lua.LTString:
		return string(v.(lua.LString))

	default:
		return nil
	}
}
```

---

### `saveCSV` and `formatValue` — writing it back

```go
// saveCSV writes the population back out, preserving input column order.
//
// Signature: func saveCSV(filename string, population []map[string]interface{}, columns []string)
//   Three parameters, no return values.
func saveCSV(filename string, population []map[string]interface{}, columns []string) {

	// Create the output file. "Create" truncates if the file exists,
	// like Python's open(filename, "w").
	f, _ := os.Create(filename)
	defer f.Close()

	// csv.NewWriter returns a *csv.Writer. w.Write(record) writes a
	// []string as one CSV row, handling quoting/escaping for you.
	// Python: writer = csv.writer(f)
	w := csv.NewWriter(f)

	// Important: the csv.Writer BUFFERS. You must Flush() at the end or
	// the last rows won't hit disk. `defer w.Flush()` runs at function
	// return, after all the writes below.
	defer w.Flush()

	// Write the header row — the original input column names, in the
	// original order.
	w.Write(columns)

	for _, person := range population {

		// make([]string, len(columns)) allocates a SLICE of the given
		// LENGTH (pre-filled with zero values — for strings, "").
		//
		// Distinguished from make([]string, 0, len(columns)), which would
		// have length 0 and capacity len(columns). Here we want length N
		// because we'll assign into it by index.
		//
		// Python: record = [""] * len(columns)
		record := make([]string, len(columns))

		for i, col := range columns {
			// Look up the value in the person's map, convert to a CSV
			// string, and store at position i in the record slice.
			// If the script added new columns, they simply don't appear
			// here — the demo doesn't discover them.
			record[i] = formatValue(person[col])
		}

		w.Write(record)
	}
}

// formatValue turns a Go value back into its CSV string form.
// This is the inverse of parseCell in spirit.
func formatValue(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "true"
		}
		return "false"
	case int:
		// strconv.Itoa = "integer to ASCII". Python: str(x)
		return strconv.Itoa(x)
	case float64:
		// FormatFloat(v, 'f', -1, 64):
		//   'f' → fixed-point notation (not 'e' for exponent)
		//   -1  → "shortest representation that round-trips" — so 26.0
		//         prints as "26" not "26.000000", but 26.5 prints as "26.5".
		//   64  → the float was 64-bit
		//
		// This is why your ages come out as integers in the CSV even
		// though they're float64 in Go after the Lua round-trip.
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return x
	default:
		// fmt.Sprintf("%v", x) is the universal "print it however makes
		// sense" verb. Python: str(x). The %v verb means "default
		// format for this type."
		return fmt.Sprintf("%v", x)
	}
}
```

---

## The Go↔Lua interface, in prose

Now the part that has no Python analogue. Here's the mental model.

### Two VMs, one boundary

You are running **two completely separate garbage collectors, two separate type systems, two separate memory spaces**. Go's garbage collector knows nothing about Lua objects. Lua's collector knows nothing about Go objects. Data passing across the boundary is *copied*, not shared.

When you call `L.NewTable()`, Lua allocates a table in **Lua's heap**. When you hold the returned `*lua.LTable` in a Go variable, you're holding an opaque handle. You cannot inspect the table's contents from Go without going through gopher-lua's API (`RawGetInt`, `ForEach`, etc.).

When you pass a Go `int` to `personTable.RawSetString("age", lua.LNumber(x))`, what actually happens is: `lua.LNumber(x)` allocates (or interns) a Lua number, and `RawSetString` stores it in the Lua table. The original Go `int` is done — you can let it be garbage collected. What lives on is a *copy*, in Lua's memory.

### The stack

The C Lua API is stack-based, and gopher-lua faithfully mirrors it. Every operation that *produces* a value pushes it onto the VM's internal stack. Every operation that *consumes* a value expects it to be there.

This is why `CallByParam` doesn't return the result — it pushes it. You then read `L.Get(-1)` (top of stack) and `L.Pop(1)` (remove it). If you forget the Pop, the stack keeps growing and eventually errors.

If this seems awkward: it is, but it's also what makes gopher-lua a thin, faithful wrapper. The stack discipline means you can always reason about "where am I" in terms of how many pushes and pops you've done since some known point.

### Values, not references

Every Lua value that crosses into Go arrives as an `lua.LValue` — an interface with concrete types `LNil`, `LBool`, `LNumber`, `LString`, `LTable`, `LFunction`, `LUserData`. To get anything useful out of it you must **type-assert**:

```go
v := L.Get(-1)              // v is lua.LValue (interface)
n := v.(lua.LNumber)        // asserted type — panics if wrong
```

The Python equivalent would be `isinstance(v, LNumber)` followed by a cast, but Python's `isinstance`/cast is dynamic and forgiving. Go's type assertion is a runtime check that **panics** on mismatch (unless you use the `, ok` form). This is the single most common source of gopher-lua panics for newcomers.

### Globals are the handshake

The mechanism by which the script sees your data is the Lua **global environment**. You call `L.SetGlobal("population", popTable)` and the script's `transition` function refers to a global `population` — which, at call time, is whatever you set it to.

But notice the reduced code actually does something slightly different: it does **not** use `SetGlobal`. It passes `popTable` as an argument to `transition()` directly via `CallByParam`. Both styles work; the argument-passing style is cleaner and avoids a global. Your full Hekate uses `SetGlobal` because it needs the data visible in more places (validation, other models). For this demo, argument-passing is the right choice.

### Mutations flow back

Here's the trick that makes the whole thing work with no data marshalling: **you don't have to marshal data back from Lua to Go, because Lua's mutation *is* the answer**.

Look at the flow:

1. Go builds `popTable` from `population`.
2. Lua's `transition(population, params)` iterates `ipairs(population)` — iterating the **same table** that `popTable` in Go points to. `person.age = person.age + 1` mutates that table **in place**.
3. Lua returns `population` — the same table, mutated.
4. Go calls `luaToPopulation(returned)` — which walks the mutated table and converts back to Go.

You *could* have the Lua script construct a brand-new table and return that instead of mutating in place, and the code would work identically, because `luaToPopulation` doesn't care whether the table it receives is the original or a copy. Most Hekate scripts mutate in place because it's more natural, and the code takes advantage of that — no copying, no double work, just a conversion at the boundary each way.

### Why `int` becomes `float64`

This bites everyone. Lua has exactly **one** number type — a 64-bit float (in gopher-lua; stock Lua 5.4 has integer and float subtypes, but gopher-lua predates that and uses float only). So:

- Go `int(25)` → Lua number 25.0
- Go `float64(25)` → Lua number 25.0 (identical)
- Lua 26.0 → Go `float64(26.0)` (cannot recover "was an int")

This is why `formatValue` has a `case float64` that does `FormatFloat(x, 'f', -1, 64)` — the `-1` says "shortest that round-trips," so 26.0 becomes `"26"` not `"26.000000"`. Without it, every age in your output CSV would have a `.0` suffix.

### Comparison with Python embedding

For contrast: if you were embedding Lua in Python (e.g. via `lupa`), the boundary is *simpler* because Python is itself dynamically typed and has a similar "anything goes" feel to Lua. `py_to_lua(obj)` can just recurse on type. But Python would *still* have the int/float problem if it round-tripped through Lua. Go is stricter — that's the trade-off: more boilerplate at the boundary, but every conversion is explicit and you can read exactly what types flow where.

---

## The complete data flow

```
┌────────────────────────────────────────────────────────────┐
│  population.csv                                             │
│    id,age,sex,alive                                         │
│    1,25,F,true                                              │
└────────────────────┬────────────────────────────────────────┘
                     │ loadCSV + parseCell
                     ▼
   ┌──────────────────────────────────────────────────────┐
   │  Go: []map[string]interface{}                        │
   │  [ {id:1, age:25, sex:"F", alive:true},  ...  ]      │
   └────────────────────┬─────────────────────────────────┘
                        │ goToLua + RawSetString + Append
                        ▼
   ┌──────────────────────────────────────────────────────┐
   │  Lua: table of tables                                │
   │  { {age=25.0, alive=true, ...}, {age=30.0, ...} }     │
   │  (all numbers are float64; Lua is 1-indexed)          │
   └────────────────────┬─────────────────────────────────┘
                        │ L.DoString(script)
                        │ L.CallByParam(transition, pop, {})
                        ▼
   ┌──────────────────────────────────────────────────────┐
   │  Lua: same table, mutated in place                   │
   │  person.age = person.age + 1                          │
   └────────────────────┬─────────────────────────────────┘
                        │ L.Get(-1) + luaToPopulation + luaToGo
                        ▼
   ┌──────────────────────────────────────────────────────┐
   │  Go: []map[string]interface{}                        │
   │  [ {id:1, age:26.0, ...}, {age:31.0, ...} ]          │
   │  (age is now float64, not int — Lua can't tell)       │
   └────────────────────┬─────────────────────────────────┘
                        │ saveCSV + formatValue
                        ▼
   ┌──────────────────────────────────────────────────────┐
   │  output.csv                                          │
   │    id,age,sex,alive                                  │
   │    1,26,F,true          ← "26" not "26.0"            │
   └──────────────────────────────────────────────────────┘
```

---

## Compile-and-run reminder

```bash
mkdir hekate-demo && cd hekate-demo
go mod init hekate-demo
# save main.go and population.csv
go mod tidy
go run .
```

If you want a single-file script feel, `go run main.go` also works once `go mod tidy` has populated `go.mod` and `go.sum`.
