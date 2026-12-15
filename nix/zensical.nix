{
  lib,
  fetchurl,
  fetchPypi,
  rustPlatform,
  python3Packages,
  versionCheckHook,
  mermaidRuntime,
}:

let
  # Zensical pins its separately published UI package to an exact version.
  # Keep the sdist hash here rather than installing it from a mutable index.
  ui = python3Packages.buildPythonPackage (finalAttrs: {
    pname = "zensical-ui";
    version = "0.0.45";
    pyproject = true;

    src = fetchurl {
      url = "https://files.pythonhosted.org/packages/c9/a3/3b877979fda1fd1156dba241c3fd03a4c580319ab1d193c07ab3adcc183b/zensical_ui-0.0.45.tar.gz";
      hash = "sha256-2JTMEir5hbJ2MTNtciClT+Ls/ICfxSEl1GfWsN7kZQM=";
    };

    build-system = [ python3Packages.hatchling ];

    postInstall = ''
      bundle="$(find "$out" -path '*/zensical_ui/templates/assets/javascripts/bundle.*.min.js' -print -quit)"
      test -n "$bundle"
      substituteInPlace "$bundle" \
        --replace-fail \
        'lt("https://unpkg.com/mermaid@12/dist/mermaid.min.js")' \
        'lt(new URL("assets/javascripts/mermaid-12.4.1.min.js",__md_scope))'
      runtime_assets="$(dirname "$bundle")"
      # Zensical copies packaged theme assets into its generated site.
      install -m 0644 \
        "${mermaidRuntime}/share/mermaid/mermaid-12.4.1.min.js" \
        "$runtime_assets/mermaid-12.4.1.min.js"
    '';
  });
in
python3Packages.buildPythonApplication (finalAttrs: {
  pname = "zensical";
  version = "0.1.6";
  pyproject = true;

  src = fetchPypi {
    inherit (finalAttrs) pname version;
    hash = "sha256-2Flq/XB8W6ZHngzLgppDcYEgxLuUPWy1X5So1UlLgQg=";
  };

  cargoDeps = rustPlatform.fetchCargoVendor {
    inherit (finalAttrs) pname version src;
    hash = "sha256-5QUr/cJe02Avi42gX+kWM7T8zkE/ZyGiL0Jn1yHQVJA=";
  };

  nativeBuildInputs = with rustPlatform; [
    maturinBuildHook
    cargoSetupHook
  ];

  dependencies = with python3Packages; [
    ui
    click
    deepmerge
    jinja2
    markdown
    pathspec
    pygments
    pymdown-extensions
    pyyaml
    tomli
  ];

  nativeCheckInputs = [ versionCheckHook ];
  versionCheckProgramArg = "--version";

  meta = {
    description = "Static site generator for documentation";
    homepage = "https://zensical.org";
    changelog = "https://github.com/zensical/zensical/releases/tag/v${finalAttrs.version}";
    license = lib.licenses.mit;
    mainProgram = "zensical";
    platforms = lib.platforms.unix;
  };
})
