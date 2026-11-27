package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"strconv"

	lua "github.com/yuin/gopher-lua"
)

// Hardcoded config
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
	// 1. Read the CSV into memory.
	population, columns := loadCSV(inputFile)
	fmt.Printf("Loaded %d people\n", len(population))

	// 2 & 3. Hand the data to Lua and run the script.
	population = runLua(script, population)

	// 4. Write the result back out.
	saveCSV(outputFile, population, columns)
	fmt.Println("Done.")
}

// loadCSV reads a CSV file. First row is the header; each subsequent row
// becomes a map from column name to value. Types are inferred per cell.
func loadCSV(filename string) ([]map[string]interface{}, []string) {
	f, _ := os.Open(filename)
	defer f.Close()// you predefine that when your done you will close the file

	records, _ := csv.NewReader(f).ReadAll()
	header := records[0]

	var population []map[string]interface{} /// this is basicaly an array of dictionarys in python
/*
in python:
person = {
    "id": 1,
    "age": 25,
    "sex": "F",
    "alive": True,
}

in go
person := map[string]interface{}{
    "id":    1,
    "age":   25,
    "sex":   "F",
    "alive": true,
}
map is a type constructor
map[string]interface{} — "make a map type out of string and interface{}"
*/

	
	for _, record := range records[1:] {// the firts row is the header so start form 1
	// here is our person dictionary 
	//map in Go is the same concept as dict in Python.
	//make = "give me an actual, usable, empty map."
		person := make(map[string]interface{})// for interface seee below
		for i, col := range header {
			person[col] = parseCell(record[i])
		}
		population = append(population, person) // addit to our list ( or slice in go)
	}
	return population, header
}

// parseCell guesses the type of a single cell.
//interface{} = "any type"
//It's Go's way of saying: "I don't know, or don't care, what type this is. It could be an int, a string, a bool, a float, anything."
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

// runLua creates a Lua state, pushes the population in as a table of
// person-tables, runs the script, calls transition(population, params),
// and converts the returned table back to Go.
func runLua(script string, population []map[string]interface{}) []map[string]interface{} {
	L := lua.NewState()
	defer L.Close()

	// Convert Go population → Lua table of tables.
	popTable := L.NewTable()
	//A Lua table is the one and only data structure in Lua
	for _, person := range population {
		personTable := L.NewTable()
		for k, v := range person {
			personTable.RawSetString(k, goToLua(L, v)) //RawSetString is the version that says: "I know exactly what I'm doing, no hooks please, just write the key."
		}
		popTable.Append(personTable)
	}

	// Run the script (defines `transition`).
	L.DoString(script)
	//running this creates the function and stores it under the global name transition

	// Call transition(population, params).
	fn := L.GetGlobal("transition") //L.GetGlobal("transition") looks up the global name and returns what is stored there
	// thi is why al our lua functions are called transition so we know what to run 
	params := L.NewTable()
	// get a fresh lua table
	L.CallByParam(
    	lua.P{Fn: fn, NRet: 1, Protect: true},   // how to call Fn: fn	which function to call,NRet: 1	how many return values to expect,Protect: true	if the Lua function errors, hand it back as a Go error
    	popTable,                                 // argument 1 → population  becomes population inside the Lua function.
    	params,                                   // argument 2 → params becomes params inside the Lua function
	)
	/*
	here is out lua function called transition
	function transition(population, params)
	  for _, person in ipairs(population) do
	    if person.alive == true then
	      person.age = person.age + 1
	    end
	  end
	  return population
	end
	
	CallByParam pushes that return value onto the stack
	*/	

// Pull the returned table off the stack and convert back to Go.
	returned := L.Get(-1).(*lua.LTable)//Get(-1) means "read the last thing on the stack(the top)".
	L.Pop(1) // then get rid of it // we are poping a stack
/* just for confusion
L.Get(-1)   // "read the item at position -1 (top)"
L.Pop(1)    // "remove 1 item from the top"
*/

	return luaToPopulation(returned)
}

// goToLua converts one Go value to its Lua equivalent.
func goToLua(L *lua.LState, v interface{}) lua.LValue {
	switch x := v.(type) { // creates is an instance of a Lua interpreter,a running Lua world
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

// luaToPopulation walks a Lua table of person-tables back into a Go slice.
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

// luaToGo converts one Lua value back to Go.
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

// saveCSV writes the population back out, preserving input column order.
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

// formatValue turns a Go value back into its CSV string form.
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
