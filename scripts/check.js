// 本脚本为 npm test 提供跨平台的 Go 格式检查、静态检查、测试、漏洞扫描和构建入口
// This script provides a cross-platform entry for npm test to run Go formatting, vet, test, vulnerability scan and build checks

const { spawnSync } = require("node:child_process");
const path = require("node:path");

const srcDir = path.join(__dirname, "..", "src");
// govulncheck 固定版本，避免同一提交在不同日期得到不同扫描结论
// Pin govulncheck so the same commit does not produce different scan results on different dates
const govulncheckVersion = "v1.9.0";

function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: srcDir,
    stdio: "inherit",
    ...options,
  });

  if (result.error) {
    console.error(`Failed to run ${command}: ${result.error.message}`);
    process.exit(1);
  }
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }
}

function checkFormat() {
  const result = spawnSync("gofmt", ["-l", "."], {
    cwd: srcDir,
    encoding: "utf8",
  });

  if (result.error) {
    console.error(`Failed to run gofmt: ${result.error.message}`);
    process.exit(1);
  }
  if (result.stderr) {
    process.stderr.write(result.stderr);
  }
  if (result.status !== 0) {
    process.exit(result.status ?? 1);
  }

  const unformatted = result.stdout.trim();
  if (unformatted) {
    console.error("gofmt reported unformatted files:");
    console.error(unformatted);
    process.exit(1);
  }
}

function runGovulncheck() {
  run("go", ["install", `golang.org/x/vuln/cmd/govulncheck@${govulncheckVersion}`]);

  const gopathResult = spawnSync("go", ["env", "GOPATH"], {
    cwd: srcDir,
    encoding: "utf8",
  });
  if (gopathResult.error) {
    console.error(`Failed to run go env GOPATH: ${gopathResult.error.message}`);
    process.exit(1);
  }
  if (gopathResult.status !== 0) {
    process.stderr.write(gopathResult.stderr);
    process.exit(gopathResult.status ?? 1);
  }

  const gopath = gopathResult.stdout.trim().split(path.delimiter)[0];
  if (!gopath) {
    console.error("go env GOPATH returned an empty path");
    process.exit(1);
  }
  const binary = path.join(
    gopath,
    "bin",
    process.platform === "win32" ? "govulncheck.exe" : "govulncheck",
  );
  run(binary, ["./..."]);
}

checkFormat();
run("go", ["vet", "./..."]);
run("go", ["test", "./..."]);
runGovulncheck();
run("go", ["build", "./..."]);
