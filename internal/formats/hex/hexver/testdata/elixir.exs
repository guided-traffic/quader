# Writes elixir.txt: Elixir's own verdict on every line of cases.txt, through Version of the Elixir that runs it.
# Run once in elixir:1.20.5-otp-29-slim (see README.md); no test runs Elixir.
[dir] = System.argv()

pre = fn
  [] -> "-"
  parts -> Enum.map_join(parts, ".", fn i when is_integer(i) -> "n#{i}"; s -> "s#{s}" end)
end

verdict = fn f ->
  try do
    f.()
  rescue
    Version.InvalidVersionError -> "error"
    Version.InvalidRequirementError -> "error"
  end
end

out =
  Path.join(dir, "cases.txt")
  |> File.read!()
  |> String.split("\n", trim: true)
  |> Enum.map(fn line ->
    result =
      case String.split(line, "\t") do
        ["version", s] ->
          case Version.parse(s) do
            {:ok, v} -> Enum.join(["ok", "#{v.major}.#{v.minor}.#{v.patch}", pre.(v.pre), v.build || "-", to_string(v)], "\t")
            :error -> "error"
          end

        ["compare", a, b] ->
          verdict.(fn -> Atom.to_string(Version.compare(a, b)) end)

        ["requirement", r] ->
          case Version.parse_requirement(r) do
            {:ok, _} -> "ok"
            :error -> "error"
          end

        ["match", v, r] ->
          verdict.(fn -> to_string(Version.match?(v, r, allow_pre: true)) end) <> "\t" <>
            verdict.(fn -> to_string(Version.match?(v, r, allow_pre: false)) end)
      end

    line <> "\t" <> result
  end)

File.write!(Path.join(dir, "elixir.txt"), Enum.join(out, "\n") <> "\n")
IO.puts("#{length(out)} cases, Elixir #{System.version()}")
