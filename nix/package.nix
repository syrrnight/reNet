{
  lib,
  buildGoModule,
  go_1_27,
  version ? "dev",
}:

(buildGoModule.override { go = go_1_27; }) {
  pname = "renet";
  inherit version;

  src = lib.fileset.toSource {
    root = ./..;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../cmd
      ../internal
    ];
  };

  vendorHash = "sha256-Px4B4SpIxul/b96P6J4vj49K6UYEKfOi1mlnfh9EBiM=";
  subPackages = [ "cmd/renet" ];
  env.CGO_ENABLED = 0;
  ldflags = [
    "-s"
    "-w"
    "-X main.version=${version}"
  ];

  # The tests bind to loopback aliases and connect to local listeners; the sandbox allows that.
  doCheck = true;

  meta = {
    description = "reNet uses all your network adapters at once: balances connections across Wi-Fi, Ethernet and tethers";
    homepage = "https://github.com/syrrnight/renet";
    license = lib.licenses.mit;
    mainProgram = "renet";
    platforms = lib.platforms.linux ++ lib.platforms.windows;
  };
}
