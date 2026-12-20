{self, ...}: {
  perSystem = {
    inputs',
    lib,
    pkgs,
    ...
  }: {
    packages.default = (pkgs.buildGoModule.override {go = inputs'.devtools.packages.go;}) {
      pname = "artisan-comp";
      version = lib.strings.trim (builtins.readFile ../VERSION);

      src = lib.fileset.toSource {
        root = ../.;
        fileset = lib.fileset.difference (lib.fileset.gitTracked ../.) (
          lib.fileset.unions [
            ../flake.nix
            ../flake.lock
            ../nix
          ]
        );
      };

      vendorHash = "sha256-rNJBLSIiPgTy5sqS7KI2CitJdI5lFk+neQlTf5/KOsw=";

      subPackages = ["cmd/artisan-comp"];

      env.CGO_ENABLED = 0;

      ldflags = ["-s" "-w"];

      doCheck = true;

      meta = {
        description = "Completion engine for zsh-fzf-artisan";
        homepage = "https://github.com/stubbedev/zsh-fzf-artisan";
        license = lib.licenses.mit;
        mainProgram = "artisan-comp";
        platforms = lib.platforms.unix;
      };
    };
  };
}
