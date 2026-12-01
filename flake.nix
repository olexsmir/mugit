{
  description = "a git server that your cow will love";
  inputs.nixpkgs.url = "github:NixOS/nixpkgs";
  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in {
      packages = forAllSystems (pkgs:
        let version = self.rev or "dev";
        in {
          default = self.packages.${pkgs.stdenv.hostPlatform.system}.mugit;
          mugit = pkgs.buildGo127Module {
            pname = "mugit";
            version = version;
            src = ./.;
            vendorHash = "sha256-dOgQM0e+mr91INfp0n6Ae1ZBfTmW4b6qb7BrZ4CLAnM=";
            ldflags = [ "-s" "-w" "-X main.version=${version}" ];
            nativeCheckInputs = [ pkgs.git ];
            meta = with pkgs.lib; {
              homepage = "https://git.olexsmir.xyz/mugit";
              license = licenses.mit;
            };
          };
        }
      );

      nixosModules.default = { config, lib, pkgs, ... }:
        with lib;
        let
          cfg = config.services.mugit;
          sshUser = if cfg.ssh-user != "" then cfg.ssh-user else cfg.user;
          configFile = if cfg.configFile != null
            then cfg.configFile
            else pkgs.writeText "config.conf" (concatStringsSep "\n" [
              "bind = \"${cfg.bind}\""
              "port = ${toString cfg.port}"
              "dir = \"${cfg.dir}\""
              "host = \"${cfg.host}\""
              "title = \"${cfg.title}\""
              "description = \"${cfg.description}\""
              "modt = \"${cfg.modt}\""
              "readmes = ${concatStringsSep ", " (map (readme: "\"${readme}\"") cfg.readmes)}"
              "ssh = ${if cfg.ssh then "true" else "false"}"
              "ssh-user = \"${sshUser}\""
              "ssh-log-file = \"${cfg.ssh-log-file}\""
              "ssh-key = ${if cfg.ssh-key == [] then "" else concatStringsSep ", " (map (key: "\"${key}\"") cfg.ssh-key)}"
              "mirror = ${if cfg.mirror then "true" else "false"}"
              "mirror-interval = \"${cfg.mirror-interval}\""
              "mirror-github-token = \"${cfg.mirror-github-token}\""
              "cache-homepage = \"${cfg.cache-homepage}\""
              "cache-readme = \"${cfg.cache-readme}\""
              "cache-diff = \"${cfg.cache-diff}\""
            ] + "\n");
        in {
          options.services.mugit = {
            enable = mkEnableOption "mugit service";

            package = mkOption {
              type = types.package;
              default = self.packages.${pkgs.stdenv.hostPlatform.system}.mugit;
              defaultText = literalExpression "self.packages.\${pkgs.stdenv.hostPlatform.system}.mugit";
              description = "The mugit package to use.";
            };

            exposeCli = mkOption {
              type = types.bool;
              default = false;
              description = "Whether to expose a mugit CLI wrapper to all system users. Runs as the mugit user and group.";
            };

            configFile = mkOption {
              type = types.nullOr types.path;
              default = null;
              description = "Path to an existing mugit configuration file. Mutually exclusive with the configuration generated from the options of this module.";
            };

            user = mkOption {
              type = types.str;
              default = "git";
              description = "User account under which mugit runs.";
            };

            group = mkOption {
              type = types.str;
              default = "git";
              description = "Group under which mugit runs.";
            };

            bind = mkOption {
              type = types.str;
              default = "";
              description = "The address the HTTP server binds to. An empty string means all interfaces";
            };
            port = mkOption {
              type = types.port;
              default = 8080;
              description = "The port the HTTP server listens on";
            };
            dir = mkOption {
              type = types.str;
              default = "";
              description = "The directory mugit scans for repositories in (required)";
            };
            host = mkOption {
              type = types.str;
              default = "";
              description = "The CNAME of the website (required)";
            };
            title = mkOption {
              type = types.str;
              default = "my mugit";
              description = "The title of the website";
            };
            description = mkOption {
              type = types.str;
              default = "";
              description = "The description of the website";
            };
            modt = mkOption {
              type = types.str;
              default = "";
              description = "The MODT shown on SSH connections";
            };
            readmes = mkOption {
              type = types.listOf types.str;
              default = [ "README.md" "readme.md" "README.html" "readme.html" "README.txt" "readme.txt" "readme" ];
              description = "The readme files to look for";
            };
            ssh = mkOption {
              type = types.bool;
              default = false;
              description = "Whether to enable SSH git access";
            };
            ssh-user = mkOption {
              type = types.str;
              default = "";
              description = "The user used for git access. Defaults to the user option.";
            };
            ssh-log-file = mkOption {
              type = types.str;
              default = "";
              description = "The file to write mugit logs to (defaults to `<dir>/mugit-ssh.log`)";
            };
            ssh-key = mkOption {
              type = types.listOf types.str;
              default = [];
              description = "A list of public SSH keys that are allowed to perform git pushes and access private repositories";
            };
            mirror = mkOption {
              type = types.bool;
              default = false;
              description = "Whether to run the mirroring worker";
            };
            mirror-interval = mkOption {
              type = types.str;
              default = "8h";
              description = "The interval at which mirroring happens";
            };
            mirror-github-token = mkOption {
              type = types.str;
              default = "";
              description = "The GitHub token used for pulling from GitHub repositories";
            };
            cache-homepage = mkOption {
              type = types.str;
              default = "5m";
              description = "How long the index page is cached";
            };
            cache-readme = mkOption {
              type = types.str;
              default = "1m";
              description = "How long a repository's readme is cached";
            };
            cache-diff = mkOption {
              type = types.str;
              default = "15m";
              description = "How long repository commit diffs are cached";
            };
          };

          config = mkIf cfg.enable {
            assertions = [
              {
                assertion = !cfg.ssh || (cfg.ssh-key != []);
                message = "SSH is enabled but no SSH keys were provided. Please add keys to services.mugit.ssh-key";
              }
            ];

            users.groups.${cfg.group} = { };
            users.users.${cfg.user} = {
              isSystemUser = true;
              useDefaultShell = true;
              group = cfg.group;
              home = cfg.dir;
              createHome = true;
              description = "mugit service user";
            };

            services.openssh = mkIf cfg.ssh {
              enable = true;
              extraConfig = ''
                Match User ${sshUser}
                    AuthorizedKeysCommand /etc/ssh/mugit_authorized_keys
                    AuthorizedKeysCommandUser ${sshUser}
                    ChallengeResponseAuthentication no
                    PasswordAuthentication no
                    AllowUsers ${sshUser}
              '';
            };

            environment.etc."ssh/mugit_authorized_keys" = mkIf cfg.ssh {
              mode = "0555";
              text = ''
                #!${pkgs.stdenv.shell}
                ${cfg.package}/bin/mugit --config ${configFile} shell keys "$1"
              '';
            };

            environment.systemPackages = lib.mkIf cfg.exposeCli [
              (pkgs.runCommandLocal "mugit-completions" {} ''
                mkdir -p $out/share/bash-completion/completions
                mkdir -p $out/share/zsh/site-functions
                mkdir -p $out/share/fish/vendor_completions.d
                ${cfg.package}/bin/mugit completion bash > $out/share/bash-completion/completions/mugit
                ${cfg.package}/bin/mugit completion zsh  > $out/share/zsh/site-functions/_mugit
                ${cfg.package}/bin/mugit completion fish > $out/share/fish/vendor_completions.d/mugit.fish
              '')
            ];

            security.wrappers = lib.mkIf cfg.exposeCli {
              mugit = {
                source =
                  let
                    mugitWrapped = pkgs.writeScriptBin "mugit" ''
                      #!${pkgs.bash}/bin/bash
                      exec ${cfg.package}/bin/mugit --config ${configFile} "$@"
                    '';
                  in
                  "${mugitWrapped}/bin/mugit";
                owner = cfg.user;
                group = cfg.group;
                setuid = true;
                setgid = true;
                permissions = "u+rx,g+rx,o+rx";
              };
            };

            systemd.services.mugit = {
              description = "mugit service";
              wantedBy = [ "multi-user.target" ];
              after = [ "network.target" ] ++ lib.optionals cfg.ssh [ "sshd.service" ];
              path = [ pkgs.git ];
              serviceConfig = {
                Type = "simple";
                User = cfg.user;
                Group = cfg.group;
                WorkingDirectory = cfg.dir;
                StateDirectory = "mugit";
                ExecStart = "${cfg.package}/bin/mugit serve --config ${configFile}";
                Restart = "on-failure";
                RestartSec = "5s";
                NoNewPrivileges = true;
                PrivateTmp = true;
                ProtectSystem = "strict";
                ProtectHome = true;
                ReadWritePaths = [ cfg.dir ];
                ProtectKernelTunables = true;
                ProtectKernelModules = true;
                ProtectControlGroups = true;
              };
            };
          };
        };
    };
}
