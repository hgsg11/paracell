{
  description = "Create isolated per-issue development cells from a project repo";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";

  outputs = { self, nixpkgs }:
    let
      supportedSystems = [
        "aarch64-darwin"
        "x86_64-darwin"
        "aarch64-linux"
        "x86_64-linux"
      ];
      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;
      version = builtins.replaceStrings [ "\n" ] [ "" ] (builtins.readFile ./VERSION);
    in
    {
      packages = forAllSystems (system:
        let
          pkgs = import nixpkgs { inherit system; };
          paracell = pkgs.buildGoModule {
            pname = "paracell";
            inherit version;

            src = self;
            vendorHash = "sha256-/j3S9Ocnkmne8FB3W80QdsxDmttj1XuFlFXHrdMl4Oc=";
            excludedPackages = [ "factory" ];

            ldflags = [
              "-s"
              "-w"
              "-X github.com/hgsg11/paracell/internal/app.Version=v${version}"
            ];

            nativeBuildInputs = [ pkgs.makeWrapper ];
            postInstall = ''
              wrapProgram $out/bin/paracell \
                --prefix PATH : ${pkgs.lib.makeBinPath [ pkgs.git pkgs.tmux ]}
            '';

            meta = {
              description = "Create isolated per-issue development cells from a project repo";
              homepage = "https://github.com/hgsg11/paracell";
              license = pkgs.lib.licenses.mit;
              mainProgram = "paracell";
            };
          };
          paracell-factory = pkgs.buildGoModule {
            pname = "paracell-factory";
            inherit version;

            src = self;
            modRoot = "factory";
            subPackages = [ "cmd/paracell-factory" ];
            vendorHash = "sha256-etyiPn0hDolwzPoTQx1l8iTQ/24KK/XWOyLJ6VLbpVU=";

            ldflags = [
              "-s"
              "-w"
            ];

            meta = {
              description = "Run the paracell software factory as a Temporal worker";
              homepage = "https://github.com/hgsg11/paracell";
              license = pkgs.lib.licenses.mit;
              mainProgram = "paracell-factory";
            };
          };
        in
        {
          inherit paracell paracell-factory;
          default = paracell;
        });

      apps = forAllSystems (system: {
        default = {
          type = "app";
          program = "${self.packages.${system}.default}/bin/paracell";
          meta.description = "Run paracell with git and tmux available";
        };
      });
    };
}
