# Recipes read as written

| File | Origin |
|---|---|
| `zlib-1.3.1-conanfile.py` (4,160 bytes) | The `conanfile.py` of the recipe revision `cac0f6daea041b0ccf42934163defb20` of `zlib/1.3.1`, fetched once, on 2026-12-20, from ConanCenter. It comes from the conan-center-index project (MIT license). |
| `acme-facts-conanfile.py` | Written for the test: every form of string, literal and requirement the reader takes or leaves out, and the classes Conan does not take. Python 3.12's `ast.parse` reads it; `ast.literal_eval` gives the facts the test expects for every attribute but `homepage`, an f-string without a field, which Python evaluates to the same string. |
