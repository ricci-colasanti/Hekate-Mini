# Lua.md — The Minimum Lua You Need for Hekate Models

You already have `GoLua.md` (how the Go works), `GO.md` (how Go works), and `LLM_PROMPT.md` (how to ask questions). This document is different: it teaches you just enough Lua to **write and modify the model scripts** inside a Hekate YAML file. Nothing else.

If you can read the aging script and change it, you know enough.

---

## 1. What Lua is (and isn't)

Lua is a small scripting language designed to be embedded inside host programs like Hekate . It has no `import`, no `class`, no `async`, no file I/O in the default sandbox. You get:

- A handful of keywords: `function`, `if`, `then`, `else`, `end`, `for`, `in`, `do`, `return`, `local`, `nil`, `true`, `false`
- One data structure: the **table**
- One loop construct that matters here: the generic `for`
- One condition: `if`

That's the entire surface area you need. Lua was designed this way deliberately — it's meant to be learned in an afternoon and embedded forever .

---

## 2. Tables: Lua's only data structure

A Lua table is an associative array: it maps **keys** to **values**. Keys can be strings, numbers, or almost anything else. A single table can act as both a list and a dictionary at the same time .

### Creating a table

```lua
-- Empty table
person = {}

-- Table with string keys (like a Python dict)
person = { name = "Alice", age = 25, alive = true }

-- Table with numeric keys (like a Python list) — Lua arrays start at 1
population = { "Alice", "Bob", "Carol" }
```

### Accessing fields

You access string keys with a dot, and numeric keys with brackets :

```lua
person.age          -- reads the "age" field
person["age"]       -- exactly the same thing

population[1]       -- "Alice" (Lua arrays are 1-indexed!)
population[2]       -- "Bob"
```

**This is the single most important thing to internalise:** your CSV headers become the **string keys** of each person table. If your CSV has a column called `age`, then inside Lua you access it as `person.age`. If the column is called `person_id`, you access it as `person.person_id`. Case-sensitive, exactly as written in the header.

### Changing fields

Assignment is the same as reading, but with `=` on the right side:

```lua
person.age = 26             -- overwrite the age
person.new_column = "hi"    -- add a field that wasn't there before
person.age = nil            -- remove the field entirely
```

Setting a field to `nil` **removes it** from the table. This is how you delete . It is not the same as setting it to `false` or `0`.

---

## 3. `if`: conditional execution

The syntax has a mandatory `then` and a mandatory `end`. Unlike Python, there is no colon and no indentation rule — the `end` closes the block .

```lua
if person.alive == true then
  person.age = person.age + 1
end
```

That's the whole pattern. Read it aloud: "**if** person's alive field **is equal to** true, **then** do this, **end**."

### Comparison operators

| Operator | Meaning |
|---|---|
| `==` | equal to (note: **two** equals signs) |
| `~=` | not equal to (not `!=`) |
| `>` `<` `>=` `<=` | the usual |

### Combining conditions

```lua
if person.alive == true and person.age >= 18 then
  -- adult and alive
end

if person.sex == "F" or person.sex == "female" then
  -- female
end
```

### `else` and `elseif`

```lua
if person.age < 18 then
  person.category = "child"
elseif person.age < 65 then
  person.category = "adult"
else
  person.category = "senior"
end
```

`elseif` is one word (no space). Each branch has its own `then`; only one `end` closes the whole thing .

### Truthiness

In Lua, **only `nil` and `false` are falsy**. Everything else — including `0` and the empty string `""` — is truthy. This catches Python programmers, because Python treats `0` and `""` as falsy .

```lua
if person.alive then          -- works if alive is a boolean
  -- runs when alive == true
end

if person.age then            -- ALWAYS runs if age exists, even if age is 0
  -- this is usually not what you want
end
```

For clarity in Hekate scripts, prefer explicit comparisons: `if person.alive == true then`.

---

## 4. `for` loops: two flavours, one you need

Lua has a numeric `for` (like Python's `for i in range(n)`) and a generic `for` (which iterates over tables). For Hekate models, **you only need the generic `for` with `ipairs`** .

### `ipairs`: iterate an array in order

```lua
for _, person in ipairs(population) do
  -- do something with person
end
```

Breaking this down:

| Piece | Meaning |
|---|---|
| `for` | start a loop |
| `_` | the index (1, 2, 3…). We don't need it, so `_` discards it. |
| `person` | the current element |
| `in` | "from" |
| `ipairs(population)` | the iterator: goes through the table in order, index 1 upward |
| `do` | start the body |
| `end` | close the loop |

`ipairs` stands for "index pairs." It iterates **in order** and **stops at the first `nil`**. Use it for arrays — which is exactly what `population` is .

### `pairs`: iterate all key-value pairs

You will rarely need this for Hekate models, but you'll see it in Lua examples:

```lua
for key, value in pairs(person) do
  -- key is a string like "age", value is the value
end
```

`pairs` iterates **in no guaranteed order** and includes string keys as well as numeric ones . If you ever need to loop over the *columns* of a person rather than the *people* in the population, this is the one.

**Rule of thumb for Hekate:** iterate people with `ipairs`. Everything else, ask yourself whether you actually need it.

---

## 5. `function`: defining the model

A Lua function has the same `end`-terminated structure as `if`:

```lua
function transition(population, params)
  -- body
  return population
end
```

Hekate requires the function to be called **exactly** `transition`, with exactly those two parameters, and it must `return` the population . The name is how Hekate finds your model — it looks up the global called `transition` after running your script.

### `return`

`return` ends the function immediately and sends a value back to the caller. In a Hekate model, the last line is always:

```lua
return population
```

Without it, Hekate receives `nil` and the round-trip back to Go breaks.

### Local variables

If you need a temporary value, use `local`:

```lua
local count = 0
for _, person in ipairs(population) do
  if person.alive == true then
    count = count + 1
  end
end
```

`local` means "this variable exists only inside the current function/loop." **Always use `local` for temporaries.** Without it, the variable becomes global, which can leak between models and cause subtle bugs. Hekate's models run in a shared VM; a global called `count` from one model could clobber another.

---

## 6. The aging script, line by line, with nothing left unexplained

```lua
function transition(population, params)
  for _, person in ipairs(population) do
    if person.alive == true then
      person.age = person.age + 1
    end
  end
  return population
end
```

**Line 1:** Define a function called `transition` that takes two things: `population` (the table of people) and `params` (an empty table in this demo; ignore it).

**Line 2:** For each person in `population`, in order, bind them to the local name `person`. Discard the index.

**Line 3:** If this person's `alive` field is `true`…

**Line 4:** …take their `age`, add 1, and store it back into the same field.

**Line 5:** Close the `if`.

**Line 6:** Close the `for`.

**Line 7:** Hand the (now-mutated) population back to Hekate.

That's it. No imports, no class, no boilerplate.

---

## 7. Modifying the script: four exercises

These are the changes you'll actually want to make. Each teaches a different piece of Lua.

### Exercise A: Age by 2

Change `person.age = person.age + 1` to `person.age = person.age + 2`. Run. Observe. This teaches assignment.

### Exercise B: Only adults

Add a second condition:

```lua
if person.alive == true and person.age >= 18 then
  person.age = person.age + 1
end
```

This teaches `and` and a second comparison.

### Exercise C: A new column

Add a field that wasn't in the CSV:

```lua
person.aged_this_year = true
```

Run it. Look at the output CSV. Hekate's toy version **will not write this column** — `saveCSV` only writes columns that came from the input header. The field exists in Lua, but it vanishes at the boundary. This teaches you the difference between the Lua table and the CSV schema.

### Exercise D: Categorise by age

```lua
if person.age < 18 then
  person.category = "child"
elseif person.age < 65 then
  person.category = "adult"
else
  person.category = "senior"
end
```

Same boundary problem: `category` won't appear in the output CSV unless you also change `saveCSV` in Go. But the Lua logic is correct and runnable.

---

## 8. What you do *not* need to learn

You will see these in Lua tutorials. Ignore them for Hekate:

| Concept | Why you don't need it here |
|---|---|
| `while` loops | Hekate runs your `transition` once per iteration; the loop is in Go |
| `repeat … until` | Same |
| Metatables / metamethods | These are how Lua implements operator overloading and inheritance. Hekate doesn't expose them to models . |
| Coroutines | Not used in Hekate models |
| The `io`, `os`, `debug` libraries | Sandboxed or irrelevant. You read CSV via Go, not via Lua. |
| `require` / modules | One script, no imports |
| String formatting (`string.format`) | Useful eventually, but not needed for the aging model |
| `pcall` / error handling | Hekate validates scripts before running them . Write correct Lua; let Hekate catch syntax errors. |

The reason Lua is a good choice for Hekate is precisely that this list exists — the language is small enough that a demographic model can be written without learning most of it.

---

## 9. Quick reference card

```lua
-- Table access
person.age                 -- read
person.age = 26            -- write
person.age = nil           -- delete

-- Condition
if condition then
  ...
elseif other then
  ...
else
  ...
end

-- Loop over people
for _, person in ipairs(population) do
  ...
end

-- Loop over fields (rare)
for key, value in pairs(person) do
  ...
end

-- Function
function transition(population, params)
  ...
  return population
end

-- Operators
==  ~=  >  <  >=  <=  and  or
```

---

## 10. Where this fits

- **`GoLua.md`** — the Go code, annotated, with the Lua bridge explained
- **`GO.md`** — Go for Python programmers
- **`LLM_PROMPT.md`** — paste into an LLM to ask questions about the Go
- **`Lua.md`** (this file) — paste into an LLM to ask questions about the Lua
- **`README.md`** — orientation and links

If you're writing a model and the Lua syntax is fighting you, this file is the reference. If the *engine* is fighting you, `GoLua.md` is the reference.
