#!/usr/bin/env escript
%% Reads every file of cases/ as hex_core 0.22.0 reads a metadata.config and writes one line per file into hex_core.txt:
%% "<file> <terms> <metadata>". <terms> is "ok" when every form of the file was read, each tokenized by safe_erl_term and parsed by
%% erl_parse:parse_term/1 after the file is decoded as UTF-8 or, failing that, as Latin-1 (as hex_tarball:do_decode_metadata/2
%% does), and then etf/<file>.etf holds term_to_binary/1 of the list of the forms; else "error". <metadata> is "ok" or "error" by
%% hex_tarball:do_decode_metadata/1.
%% It first writes cases/hex_core-create.config, the metadata.config hex_tarball:create/2 makes for the map below, the call
%% Mix's mix hex.build makes. Run with hex_core's modules on the code path (testdata/README.md).
main([Dir]) ->
    Cases = filename:join(Dir, "cases"),
    ok = file:write_file(filename:join(Cases, "hex_core-create.config"), created()),
    {ok, Names} = file:list_dir(Cases),
    Lines = [line(Name, filename:join(Cases, Name), filename:join([Dir, "etf", Name ++ ".etf"])) || Name <- lists:sort(Names)],
    ok = file:write_file(filename:join(Dir, "hex_core.txt"), Lines).

created() ->
    Meta = #{
        <<"name">> => <<"acme_hello">>,
        <<"version">> => <<"1.0.0">>,
        <<"app">> => <<"acme_hello">>,
        <<"description">> => <<"Grüße, \"quoted\", a tab\tand a backslash at the end\\"/utf8>>,
        <<"elixir">> => <<"~> 1.20">>,
        <<"licenses">> => [<<"Apache-2.0">>],
        <<"links">> => #{<<"GitHub">> => <<"https://github.com/acme/hello">>},
        <<"build_tools">> => [<<"mix">>],
        <<"files">> => [<<"mix.exs">>, <<"lib/acme_hello.ex">>],
        <<"requirements">> => #{
            <<"jason">> => #{<<"app">> => <<"jason">>, <<"optional">> => false, <<"requirement">> => <<"~> 1.4">>,
                             <<"repository">> => <<"hexpm">>},
            <<"decimal">> => #{<<"app">> => <<"decimal">>, <<"optional">> => true,
                               <<"requirement">> => <<"~> 1.0 or ~> 2.0">>, <<"repository">> => <<"hexpm">>}
        },
        <<"extra">> => #{<<"bytes">> => <<0, 1, 255>>, <<"count">> => 3}
    },
    Files = [{"mix.exs", <<"defmodule AcmeHello.MixProject do\nend\n">>},
             {"lib/acme_hello.ex", <<"defmodule AcmeHello do\nend\n">>}],
    {ok, #{tarball := Tarball}} = hex_tarball:create(Meta, Files),
    {ok, Members} = hex_erl_tar:extract({binary, Tarball}, [memory]),
    {_, Config} = lists:keyfind("metadata.config", 1, Members),
    Config.

line(Name, Path, Etf) ->
    {ok, Bin} = file:read_file(Path),
    Terms = case forms(chars(Bin)) of
        {ok, Forms} -> ok = file:write_file(Etf, term_to_binary(Forms)), "ok";
        error -> "error"
    end,
    Metadata = case hex_tarball:do_decode_metadata(Bin) of
        #{} -> "ok";
        _ -> "error"
    end,
    io_lib:format("~s ~s ~s~n", [Name, Terms, Metadata]).

chars(Bin) ->
    case unicode:characters_to_list(Bin, utf8) of
        L when is_list(L) -> L;
        _ -> binary_to_list(Bin)
    end.

forms(Chars) ->
    case safe_erl_term:string(Chars) of
        {ok, Tokens, _} -> parse(Tokens, [], []);
        _ -> error
    end.

parse([], [], []) -> error;
parse([], [], Acc) -> {ok, lists:reverse(Acc)};
parse([], _Pending, _Acc) -> error;
parse([{dot, _} = Dot | Rest], Pending, Acc) ->
    case erl_parse:parse_term(lists:reverse([Dot | Pending])) of
        {ok, Term} -> parse(Rest, [], [Term | Acc]);
        _ -> error
    end;
parse([Token | Rest], Pending, Acc) ->
    parse(Rest, [Token | Pending], Acc).
