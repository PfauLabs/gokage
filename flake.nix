{
  description = "gokage, a whole-module Go linter against AI slop";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      inherit (nixpkgs) lib;

      # No manifest holds the version, but the release workflow cuts the changelog just
      # before the tag, so its first released heading is the version of a tag.
      headings = builtins.filter (match: match != null) (
        map (builtins.match "## \\[([0-9][^]]*)].*") (
          lib.splitString "\n" (builtins.readFile ./CHANGELOG.md)
        )
      );
      version = if headings == [ ] then "0.0.0" else lib.head (lib.head headings);

      gokage =
        pkgs:
        pkgs.buildGoModule {
          pname = "gokage";
          inherit version;
          src = self;
          subPackages = [ "." ];

          # Set it to lib.fakeHash, and `nix build` prints the new one. With proxyVendor it
          # changes only with go.sum, and not with the packages that gokage imports.
          proxyVendor = true;
          vendorHash = "sha256-r1ClSm5fJxZsc3uGZjtcr3fzOg7RN1DnLe93ofrMSOo=";

          env.CGO_ENABLED = 0;
          ldflags = [
            "-s"
            "-w"
            "-X main.version=${version}"
          ];

          # The tests load modules with the go command, which has no network here. CI runs them.
          doCheck = false;

          # gokage calls the go command: the one of the user if there is one, else this one.
          allowGoReference = true;
          nativeBuildInputs = [ pkgs.makeWrapper ];
          postInstall = ''
            wrapProgram $out/bin/gokage --suffix PATH : ${lib.makeBinPath [ pkgs.go ]}
          '';

          doInstallCheck = true;
          installCheckPhase = ''
            test "$($out/bin/gokage --version)" = "gokage ${version}"
          '';

          meta = {
            description = "Whole-module Go linter against AI slop";
            homepage = "https://github.com/PfauLabs/gokage";
            license = lib.licenses.mit;
            mainProgram = "gokage";
          };
        };
    in
    {
      packages =
        lib.genAttrs
          [
            "x86_64-linux"
            "aarch64-linux"
            "aarch64-darwin"
          ]
          (system: {
            default = gokage nixpkgs.legacyPackages.${system};
          });
    };
}
