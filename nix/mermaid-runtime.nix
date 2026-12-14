{
  lib,
  stdenvNoCC,
  fetchurl,
}:

let
  version = "12.4.1";
  src = fetchurl {
    url = "https://registry.npmjs.org/mermaid/-/mermaid-${version}.tgz";
    hash = "sha256-RRUApz8/JPbJc7pIndEs3vo5NRHRTDQlA3tboCKjTdY=";
  };
in
stdenvNoCC.mkDerivation {
  pname = "mermaid-runtime";
  inherit version src;

  dontUnpack = true;

  installPhase = ''
    runHook preInstall
    tar -xzf "$src" -C "$TMPDIR" \
      package/dist/mermaid.min.js \
      package/LICENSE \
      package/THIRD_PARTY_NOTICES
    install -Dm644 "$TMPDIR/package/dist/mermaid.min.js" \
      "$out/share/mermaid/mermaid-${version}.min.js"
    install -Dm644 "$TMPDIR/package/LICENSE" \
      "$out/share/mermaid/LICENSE"
    install -Dm644 "$TMPDIR/package/THIRD_PARTY_NOTICES" \
      "$out/share/mermaid/THIRD_PARTY_NOTICES"
    runHook postInstall
  '';

  meta = {
    description = "Pinned Mermaid browser runtime and license notices";
    homepage = "https://mermaid.js.org/";
    license = lib.licenses.mit;
    platforms = lib.platforms.unix;
  };
}
