# Handoff Document: Hekate Toy (Go + Lua Microsimulation)

**Purpose of this document:** To be given verbatim to an LLM so it can answer your questions about this codebase and the Go language features it relies on. The LLM should treat this as authoritative context.

---

## 1. What this code is

A minimal microsimulation engine in Go, written for teaching. It reads a CSV population file, exposes that data to an embedded Lua script, runs the script's `transition()` function over the population, and writes the result back to CSV. It is a stripped-down version of a larger "Hekate" engine. Everything is hardcoded: input file, output file, and the Lua script itself.

**The four steps, in order:**
1. Read CSV → `[]map[string]interface{}`
2. Convert Go maps → Lua table of tables
3. Run Lua `transition(population, params)` and convert the returned table back to Go
4. Write CSV

**Dependencies:** Go 1.18+ (for `any` if used), `github.com/yuin/gopher-lua`.

**Build/run:**
```bash
go mod init hekate-demo
go mod tidy
go run .
```

---

## 2. The complete source (`main.go`)

```go
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"

	lua "github.com/yuin/gopher-lua"
)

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

func main() {
	population, columns := loadCSV(inputFile)
	fmt.Printf("Loaded %d people\n", len(population))

	population = runLua(script, population)

	saveCSV(outputFile, population, columns)
	fmt.Println("Done.")
}

func loadCSV(filename string) ([]map[string]interface{}, []string) {
	f, _ := os.Open(filename)
	defer f.Close()

	records, _ := csv.NewReader(f).ReadAll()
	header := records[0]

	var population []map[string]interface{}
	for _, record := range records[1:] {
		person := make(map[string]interface{})
		for i, col := range header {
			person[col] = parseCell(record[i])
		}
		population = append(population, person)
	}
	return population, header
}

func parseCell(raw string) interface{} {
	if raw == "" {
		return nil
	}
	if raw == "true" {
		return true
	}
	if raw == "false" {
		return false
	}
	if n, err := strconv.Atoi(raw); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		return f
	}
	return raw
}

func runLua(script string, population []map[string]interface{}) []map[string]interface{} {
	L := lua.NewState()
	defer L.Close()

	popTable := L.NewTable()
	for _, person := range population {
		personTable := L.NewTable()
		for k, v := range person {
			personTable.RawSetString(k, goToLua(L, v))
		}
		popTable.Append(personTable)
	}

	L.DoString(script)

	fn := L.GetGlobal("transition")
	params := L.NewTable()

	L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}, popTable, params)

	returned := L.Get(-1).(*lua.LTable)
	L.Pop(1)

	return luaToPopulation(returned)
}

func goToLua(L *lua.LState, v interface{}) lua.LValue {
	switch x := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(x)
	case int:
		return lua.LNumber(x)
	case float64:
		return lua.LNumber(x)
	case string:
		return lua.LString(x)
	default:
		return lua.LNil
	}
}

func luaToPopulation(tbl *lua.LTable) []map[string]interface{} {
	var population []map[string]interface{}
	for i := 1; i <= tbl.Len(); i++ {
		personTable := tbl.RawGetInt(i).(*lua.LTable)
		person := make(map[string]interface{})
		personTable.ForEach(func(k, v lua.LValue) {
			if k.Type() == lua.LTString {
				person[k.String()] = luaToGo(v)
			}
		})
		population = append(population, person)
	}
	return population
}

func luaToGo(v lua.LValue) interface{} {
	switch v.Type() {
	case lua.LTNil:
		return nil
	case lua.LTBool:
		return bool(v.(lua.LBool))
	case lua.LTNumber:
		return float64(v.(lua.LNumber))
	case lua.LTString:
		return string(v.(lua.LString))
	default:
		return nil
	}
}

func saveCSV(filename string, population []map[string]interface{}, columns []string) {
	f, _ := os.Create(filename)
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	w.Write(columns)
	for _, person := range population {
		record := make([]string, len(columns))
		for i, col := range columns {
			record[i] = formatValue(person[col])
		}
		w.Write(record)
	}
}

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
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return x
	default:
		return fmt.Sprintf("%v", x)
	}
}
```

---

## 3. Data flow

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

**Critical invariants:**
- Lua is 1-indexed; Go is 0-indexed. `gopher-lua`'s `Append` and `Len` handle the transition.
- All Lua numbers are `float64`. An `int` from Go comes back as `float64`. `formatValue`'s `-1` precision argument is what makes `26.0` print as `"26"`.
- The population length must not change. This demo does not check; the full Hekate does.
- Map iteration order is randomized in Go. This demo does **not** sort output rows. Row order can vary between runs.

---

## 4. Go concepts the LLM should know are in play

Use this section to anchor questions. If your question is "why does X look like that?", the answer is probably in one of these.

### 4.1 Packages and imports
- `package main` = executable. `func main()` is the entry point.
- Import paths: standard library packages are short (`fmt`, `os`); third-party are domain-qualified (`github.com/yuin/gopher-lua`).
- Alias `lua "github.com/yuin/gopher-lua"` means the package is referred to as `lua` in the code.

### 4.2 Variables
- `var x T` declares. `x := v` declares + infers. `x = v` reassigns.
- Unused local variables are a compile error. `_` discards a value.
- `const ( ... )` declares compile-time constants. Backtick strings are raw (no escapes, multi-line).

### 4.3 Composite types
- `[]T` — slice (≈ Python list). Growable with `append`, which returns a new slice: **must reassign**.
- `map[K]V` — dict. Iteration order is randomized. Zero value is `nil` (safe to read, not to write).
- `interface{}` (or `any`) — the "anything" type. Values must be type-switched to be used.
- `make(map[string]interface{})` allocates an empty map.
- `make([]string, n)` allocates a slice of length n, pre-filled with zero values.

### 4.4 Functions
- Types come after names: `func f(a int, b string) (int, error)`.
- Multiple return values are native. Parentheses omitted if only one.
- `defer f()` schedules a call to run when the enclosing function returns — used for `defer f.Close()` and `defer w.Flush()`.

### 4.5 Control flow
- `for` is the only loop keyword. No `while`.
- `for i, v := range slice` gives index, value. `_` discards.
- `for k, v := range map` gives key, value, in **randomized** order.
- `switch x := v.(type)` — type switch. The only way to inspect an `interface{}`.
- `if x, err := f(); err == nil { }` — init statement scoped to the if.

### 4.6 Errors
- No exceptions. Functions that can fail return an `error` value.
- `if err != nil { ... }` is the idiom.
- This demo ignores every error with `_`. That is deliberate and wrong for production.

### 4.7 Pointers
- `*T` is a reference to a T. No pointer arithmetic.
- `lua.NewState()` returns `*lua.LState`. You pass it to every gopher-lua call.
- Method calls on pointers are automatic; no explicit dereference needed.

---

## 5. The gopher-lua API, as used here

| Call | Meaning |
|---|---|
| `lua.NewState()` | Create a VM. Returns `*lua.LState`. |
| `L.Close()` | Free the VM. Always `defer`. |
| `L.NewTable()` | Create an empty Lua table. Returns `*lua.LTable`. |
| `tbl.RawSetString(k, v)` | Set `tbl[k] = v` for string key `k`, bypassing metamethods. |
| `tbl.Append(v)` | Append `v` to the array part (index 1, 2, 3...). |
| `L.DoString(src)` | Compile and execute Lua source. Defines globals. |
| `L.GetGlobal(name)` | Read a global. Returns `lua.LValue`. |
| `L.CallByParam(p, args...)` | Call a Lua function. Return value goes on the stack. |
| `lua.P{Fn, NRet, Protect}` | Call descriptor: function, expected return count, error-catching. |
| `L.Get(-1)` | Read top of stack. Negative indices count from top. |
| `L.Pop(n)` | Pop n values. **Must** match what was pushed. |
| `tbl.Len()` | Array-part length (integer keys 1..N). |
| `tbl.RawGetInt(i)` | Read index i. Returns `lua.LValue`. |
| `tbl.ForEach(f)` | Iterate all key-value pairs. `f` is `func(k, v lua.LValue)`. |
| `v.Type()` | Dynamic type: `LTNil`, `LTBool`, `LTNumber`, `LTString`, `LTTable`, `LTFunction`. |
| `v.(lua.LNumber)` | Type assertion. Panics if wrong type. |
| `lua.LNil`, `lua.LBool(x)`, `lua.LNumber(x)`, `lua.LString(x)` | Constructors for the four scalar Lua types. |

**The stack is the return channel.** `CallByParam` does not return the Lua function's return value; it pushes it. You read with `L.Get(-1)` and must `L.Pop(1)`.

**All Lua numbers are float64.** Go `int` → `LNumber` → Go `float64`. Lossy by design.

---

## 6. Known limitations (deliberate, for teaching)

An LLM answering questions should acknowledge these as intentional, not bugs:

- No error handling anywhere.
- No sorting of output rows (order may vary between runs).
- Population length must not change in Lua; not checked.
- Nested tables (lists, sub-dicts) are not round-tripped — `goToLua` and `luaToGo` handle only scalars.
- No validation, no logging, no config file.
- `params` table is always empty.

The full Hekate fixes all of these. Do not suggest "fixing" them here unless the user asks to extend the demo.

---

## 7. How to use this document

**For the LLM receiving this:** Treat sections 1–6 as ground truth about the codebase. When the user asks "why does X do Y?", answer by referencing the specific Go construct (section 4) or gopher-lua call (section 5) involved. If the user asks to extend the code, preserve the demo's minimal character unless they explicitly ask for production hardening.

**For the user:** Give the LLM this entire document as a system prompt or first message, then ask your questions. Example:

> "Here is my Hekate demo handoff. [paste]. Question: why does `person.age = person.age + 1` in the Lua script produce a `float64` in the output CSV, and where exactly does the conversion happen?"

Good questions to ask, given this context:
- "What changes if I want the Lua script to add a new column?"
- "How would I make the output sorted by ID?"
- "Why does `for k, v := range person` sometimes produce a different order?"
- "What would I change in `goToLua`/`luaToGo` to support nested tables?"
- "How do I surface errors from `DoString` instead of ignoring them?"
- "What is the minimal change to let Lua add or remove people?"

Questions the LLM should redirect or flag:
- Anything about YAML config (not present in this version).
- Anything about iterations/loops (not present).
- Anything about deterministic RNG or statistical functions (not present).

---

## 8. One-paragraph summary for the LLM

*The code is a four-step pipeline: CSV → Go maps → Lua tables → mutated Lua tables → Go maps → CSV. The interesting part is the two conversion functions `goToLua` and `luaToGo`, which bridge between Go's statically-typed world and Lua's dynamically-typed, float-only, 1-indexed world. The bridge is lossy (ints become float64) and flat (no nested tables). The gopher-lua API uses a value stack for return values, requires explicit `Pop` calls, and forces type assertions on every value crossing the boundary. The rest of the code is CSV plumbing. Error handling is deliberately absent; map iteration order is deliberately unsorted. Questions about "fixing" these should first ask whether the user wants to preserve the demo's minimal character.*
