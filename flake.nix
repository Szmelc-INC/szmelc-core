{
  description = "Szmelc Core: the base of all Szmelc software";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      version = "0.12.1";
      each = f: nixpkgs.lib.genAttrs [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ]
        (system: f nixpkgs.legacyPackages.${system});
    in {
      packages = each (pkgs: {
        default = pkgs.buildGoModule {
          pname = "szmelc";
          inherit version;
          src = self;
          vendorHash = null; # modules are vendored in the repository
          env.CGO_ENABLED = 0;
          ldflags = [ "-s" "-w" "-X github.com/Szmelc-INC/szmelc-core/internal/cli.Version=${version}" ];
          nativeBuildInputs = [ pkgs.installShellFiles ];
          postInstall = ''
            mv $out/bin/szmelc-core $out/bin/szmelc
            installShellCompletion --cmd szmelc --bash completions/szmelc.bash --zsh completions/_szmelc --fish completions/szmelc.fish
          '';
          meta = {
            description = "The base of all Szmelc software: find, install, update and switch it on any system";
            homepage = "https://github.com/Szmelc-INC/szmelc-core";
            license = pkgs.lib.licenses.mit;
            mainProgram = "szmelc";
          };
        };
      });
      apps = each (pkgs: {
        default = { type = "app"; program = "${self.packages.${pkgs.stdenv.hostPlatform.system}.default}/bin/szmelc"; };
      });
      devShells = each (pkgs: { default = pkgs.mkShell { packages = [ pkgs.go pkgs.gopls pkgs.gnumake ]; }; });
    };
}
