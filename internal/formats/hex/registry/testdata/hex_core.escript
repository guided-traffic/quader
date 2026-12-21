#!/usr/bin/env escript
%% Writes hex_core.txt: registry payloads as hex_core 0.22.0 encodes them, and a repository with root keys signed by hex_core's
%% builders. With "check" it reads the files a Quader test program wrote and prints hex_core's verdict on each.
%% Run as testdata/README.md says; the first argument is the directory of hex_core's compiled modules.
-mode(compile).
-include_lib("public_key/include/public_key.hrl").

main([Ebin, "golden", Out]) ->
    true = code:add_patha(Ebin),
    {ok, F} = file:open(Out, [write]),
    Line = fun(Name, Bin) -> io:format(F, "~s ~s~n", [Name, binary:encode_hex(Bin, lowercase)]) end,
    Line("package", hex_registry:encode_package(package())),
    Line("names", hex_registry:encode_names(names())),
    Line("versions", hex_registry:encode_versions(versions())),
    chain(Line),
    ok = file:close(F);
main([Ebin, "check", Dir]) ->
    true = code:add_patha(Ebin),
    check(Dir).

package() ->
    #{
        name => <<"acme_hello">>,
        repository => <<"hexpm">>,
        releases => [
            #{
                version => <<"0.1.0">>,
                inner_checksum => binary:copy(<<16#11>>, 32),
                outer_checksum => binary:copy(<<16#AA>>, 32),
                dependencies => [
                    #{package => <<"tiny">>, requirement => <<"~> 1.0">>},
                    #{package => <<"decimal">>, requirement => <<">= 0.0.0">>, optional => true, app => <<"dec">>}
                ],
                published_at => #{seconds => 1797900000, nanos => 5}
            },
            #{
                version => <<"0.2.0-rc.1">>,
                inner_checksum => binary:copy(<<16#22>>, 32),
                outer_checksum => binary:copy(<<16#BB>>, 32),
                dependencies => [],
                retired => #{reason => 'RETIRED_SECURITY', message => <<"broken">>},
                advisory_indexes => [0],
                published_at => #{seconds => 1797990000, nanos => 0}
            }
        ],
        advisories => [
            #{
                id => <<"GHSA-aaaa-bbbb-cccc">>,
                summary => <<"A flaw">>,
                html_url => <<"https://osv.dev/vulnerability/GHSA-aaaa-bbbb-cccc">>,
                severity => 'SEVERITY_HIGH',
                cvss_score => 7.5,
                api_url => <<"https://api.osv.dev/v1/vulns/GHSA-aaaa-bbbb-cccc">>,
                aliases => [<<"CVE-2026-0001">>]
            }
        ]
    }.

names() ->
    #{
        repository => <<"hexpm">>,
        packages => [
            #{name => <<"acme_hello">>, updated_at => #{seconds => 1797990000, nanos => 0}},
            #{name => <<"tiny">>}
        ]
    }.

versions() ->
    #{
        repository => <<"hexpm">>,
        packages => [
            #{name => <<"acme_hello">>, versions => [<<"0.1.0">>, <<"0.2.0-rc.1">>], retired => [1], with_advisories => [1]},
            #{name => <<"tiny">>, versions => [<<"1.0.0">>]}
        ]
    }.

ec(Curve) -> public_key:generate_key({namedCurve, Curve}).

key(Algorithm, Private) ->
    #{algorithm => Algorithm, public_key => hex_registry:public_key_der(Private), status => 'KEY_ACTIVE'}.

%% Three root keys (two P-384, one P-256) of which two sign, an intermediate key, a signing key, a freshness key and an RSA key,
%% all made for this run: the files are checked at "now".
chain(Line) ->
    Now = erlang:system_time(second),
    [R1, R2, R3] = [ec(secp384r1), ec(secp384r1), ec(secp256r1)],
    I = ec(secp256r1),
    S = ec(secp384r1),
    Fr = ec(secp256r1),
    Rsa = public_key:generate_key({rsa, 2048, 65537}),
    P384 = 'KEY_ALGORITHM_ECDSA_P384_SHA384',
    P256 = 'KEY_ALGORITHM_ECDSA_P256_SHA256',
    Intermediate = hex_registry:build_intermediate_keys(
        #{
            version => 4,
            expires_at => Now + 300 * 86400,
            intermediate_keys => [key(P256, I)],
            root_keys => [key(P384, R1), key(P384, R2), key(P256, R3)]
        },
        [R1, R2]
    ),
    Signing = hex_registry:build_signing_keys(
        #{version => 7, expires_at => Now + 30 * 86400, signing_keys => [key(P384, S)], freshness_keys => [key(P256, Fr)]},
        [I]
    ),
    Package = hex_registry:build_package(package(), Rsa, [S]),
    Payload = hex_registry:encode_package(package()),
    Freshness = hex_registry:build_freshness(crypto:hash(sha256, Payload), Now + 86400, [Fr]),
    #'RSAPrivateKey'{modulus = N, publicExponent = E} = Rsa,
    RsaPem = public_key:pem_encode([public_key:pem_entry_encode('SubjectPublicKeyInfo', {'RSAPublicKey', N, E})]),
    Line("chain_now", integer_to_binary(Now)),
    [Line("chain_root_" ++ integer_to_list(X), hex_registry:public_key_der(K)) || {X, K} <- [{1, R1}, {2, R2}, {3, R3}]],
    Line("chain_intermediate", Intermediate),
    Line("chain_signing", Signing),
    Line("chain_package", Package),
    Line("chain_freshness", Freshness),
    Line("chain_rsa_public", RsaPem).

read(Dir, Name) ->
    {ok, B} = file:read_file(filename:join(Dir, Name)),
    B.

%% The files a Quader test program wrote: a package signed with one RSA key, and a repository with root keys.
check(Dir) ->
    Pem = read(Dir, "rsa_public.pem"),
    io:format("rsa: ~p~n", [element(1, hex_registry:unpack_package(read(Dir, "rsa_package"), <<"hexpm">>, <<"acme_hello">>, Pem))]),
    Now = binary_to_integer(read(Dir, "now")),
    Roots = [
        begin
            Der = read(Dir, "root_" ++ integer_to_list(X)),
            {ok, Alg} = hex_registry:public_key_algorithm(Der),
            #{algorithm => Alg, public_key => Der, status => 'KEY_ACTIVE'}
        end
     || X <- [1, 2, 3]
    ],
    Lists = #{intermediate => read(Dir, "intermediate"), signing => read(Dir, "signing")},
    Opts = #{root_keys => Roots, root_threshold => 2, min_version => 3, now => Now},
    io:format("update_key_lists: ~p~n", [element(1, hex_registry:update_key_lists(Lists, none, Opts))]),
    {ok, #{signing_keys := SigningKeys}} = hex_registry:unpack_key_lists(Lists, Opts),
    {ok, Signed} = hex_registry:gunzip(read(Dir, "package"), infinity),
    {ok, Payload} = hex_registry:decode_and_verify_signatures(Signed, package, SigningKeys),
    io:format("decode_and_verify_signatures: ok~n"),
    io:format("as names: ~p~n", [hex_registry:decode_and_verify_signatures(Signed, names, SigningKeys)]),
    io:format(
        "check_freshness: ~p~n",
        [element(1, hex_registry:check_freshness(read(Dir, "freshness"), crypto:hash(sha256, Payload), SigningKeys, #{now => Now}))]
    ).
