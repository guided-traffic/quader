#!/usr/bin/env escript
%% Writes term_to_binary/1 of each named term as one line "<name> <hex>" into accepted.txt and refused.txt of the directory it is
%% given (testdata/README.md says how it was run).
%% The accepted terms are the shapes of Hex's API bodies, the older ones what releases before OTP 26 write, the refused ones what
%% the decoder must never read.
main([Dir]) ->
    Accepted = [
        {error_404, #{<<"status">> => 404, <<"message">> => <<"Page not found">>}},
        {validation_422, #{<<"status">> => 422, <<"message">> => <<"Validation error(s)">>,
                           <<"errors">> => #{<<"version">> => <<"must be a version Elixir reads">>,
                                             <<"requirements">> => #{<<"decimal">> => <<"is not a package name">>}}}},
        {publish_201, #{<<"version">> => <<"0.1.0">>, <<"html_url">> => nil, <<"url">> => <<"http://quader/api/hex/p/r/api/packages/acme_tiny/releases/0.1.0">>,
                        <<"checksum">> => <<"c8d560ead9af89b4a06b7f780d9d359e3882477e51d5284cf8fced89c0066a71">>,
                        <<"has_docs">> => false, <<"retired">> => true, <<"downloads">> => 0, <<"configs">> => #{}, <<"meta">> => []}},
        {users_me, #{<<"username">> => <<"ci">>, <<"organizations">> => []}},
        %% the body Hex 2.8.0's Hex.API.Release.retire/5 builds for "mix hex.retire acme_tiny 0.1.0 security --message broken" and
        %% hex_api.erl's encode_body/1 encodes with term_to_binary/1
        {retire_body, #{<<"reason">> => <<"security">>, <<"message">> => <<"broken">>}},
        {integers, [0, 1, 255, 256, -1, 2147483647, -2147483648, 2147483648, -2147483649, 9223372036854775807, -9223372036854775808]},
        {charlist, "abc"},
        {unicode_list, [104, 233, 8364]},
        {empty, [[], <<>>, #{}, {}]},
        {tuple, {ok, <<"x">>, [1, 2]}},
        {atoms, [true, false, nil, 'quoted atom', 'héllo']},
        {mixed_keys, #{1 => a, <<"b">> => 2, [] => 3, {t} => 4}},
        {nested, [[[[<<"deep">>]]]]},
        {bytes, <<0, 1, 2, 255>>}
    ],
    Refused = [
        {fun_ext, term_to_binary(fun() -> ok end)},
        {export_ext, term_to_binary(fun erlang:self/0)},
        {reference, term_to_binary(make_ref())},
        {pid, term_to_binary(self())},
        {port, term_to_binary(hd(erlang:ports()))},
        {float, term_to_binary(1.5)},
        {compressed, term_to_binary(lists:duplicate(64, <<"aaaa">>), [compressed])},
        {small_big_past_int64, term_to_binary(1 bsl 64)},
        {improper_list, term_to_binary([a | b])},
        {bitstring, term_to_binary(<<1:3>>)}
    ],
    %% read, though term_to_binary/1 of OTP 26 and later writes them otherwise: the Latin-1 atoms of older releases
    Older = [
        {atoms_latin1, term_to_binary([abc, 'héllo', true], [{minor_version, 1}])}
    ],
    ok = file:write_file(filename:join(Dir, "accepted.txt"),
                         [lines([{N, term_to_binary(T)} || {N, T} <- Accepted]), lines([{"older_" ++ atom_to_list(N), B} || {N, B} <- Older])]),
    ok = file:write_file(filename:join(Dir, "refused.txt"), lines(Refused)).

lines(Named) -> [io_lib:format("~s ~s~n", [Name, hex(B)]) || {Name, B} <- Named].

hex(B) -> [io_lib:format("~2.16.0b", [X]) || <<X>> <= B].
