#!/usr/bin/env python3
"""检查仓库目录是否符合 repo-layout 的规则。只读，不联网。

用法: python3 check-layout.py [仓库目录]      默认当前目录

只看 Git 已跟踪或已暂存的文件，内容取工作区里的。形状、源码目录和例外登记在根目录的 .repo-layout.json。
退出码: 0 没有错误（可以有提醒）；1 有错误；2 用法不对、不是 Git 仓库根目录，或登记文件无法解析。
"""
import html
import json
import os
import posixpath
import re
import subprocess
import sys
from collections import Counter
from fnmatch import fnmatchcase
from urllib.parse import unquote

CONFIG = ".repo-layout.json"
EXAMPLE = '{"shape": "single", "source": ["src"], "exceptions": [{"path": "路径", "reason": "理由"}]}'

# 提醒线
MAX_AGENTS_LINES = 200
MAX_DIR_FILES = 40
MAX_FILE_LINES = 800

# 根目录允许的目录和文件；点开头的一律放行
ROOT_DIRS = "docs specs scripts deploy gradle *.xcodeproj *.xcworkspace".split()
ROOT_FILES = """
README* AGENTS.md CLAUDE.md LICENSE* CHANGELOG.md CONTRIBUTING.md SECURITY.md THIRD_PARTY_NOTICES.md
Makefile justfile Justfile Taskfile.yml Taskfile.yaml Procfile
Dockerfile Dockerfile.* Containerfile compose*.yml compose*.yaml docker-compose*.yml docker-compose*.yaml docker-bake.hcl
go.mod go.sum go.work go.work.sum staticcheck.conf buf.yaml buf.lock buf.*.yaml sqlc.yml sqlc.yaml
package.json package-lock.json npm-shrinkwrap.json pnpm-lock.yaml pnpm-workspace.yaml yarn.lock bun.lock bun.lockb
deno.json deno.jsonc deno.lock tsconfig.json tsconfig.*.json jsconfig.json biome.json biome.jsonc components.json
nx.json turbo.json lerna.json knip.json *.workspace.ts *.config.js *.config.cjs *.config.mjs *.config.ts *.config.cts *.config.mts *.config.json
pyproject.toml setup.py setup.cfg requirements*.txt uv.lock poetry.lock pdm.lock Pipfile Pipfile.lock MANIFEST.in
environment.yml tox.ini pytest.ini mypy.ini ruff.toml noxfile.py conftest.py
Cargo.toml Cargo.lock rust-toolchain rust-toolchain.toml rustfmt.toml clippy.toml deny.toml build.rs
Package.swift Package.resolved Podfile Podfile.lock project.yml
pom.xml mvnw mvnw.cmd build.gradle build.gradle.kts settings.gradle settings.gradle.kts gradle.properties gradlew gradlew.bat
Gemfile Gemfile.lock Rakefile *.gemspec composer.json composer.lock mix.exs mix.lock pubspec.yaml pubspec.lock
analysis_options.yaml CMakeLists.txt CMakePresets.json meson.build meson_options.txt
WORKSPACE MODULE.bazel MODULE.bazel.lock BUILD.bazel flake.nix flake.lock
lefthook.yml renovate.json codecov.yml mkdocs.yml netlify.toml vercel.json wrangler.toml wrangler.json wrangler.jsonc fly.toml
""".split()

SOURCE_EXT = tuple(".go .swift .ts .tsx .js .jsx .vue .py .rs .java .kt".split())
TEST_DIR = re.compile(r"(tests?|__tests__|testdata|e2e|\w+Tests)$")
TEST_FILE = re.compile(r"(test_.*|conftest)\.py$|tests?\.\w+$|.*(_tests?|\.test|\.spec|Tests?)\.\w+$")
LOCALE_DIRS = {"i18n", "locale", "locales", "translations"}
GENERATED = re.compile(r"自动生成|@generated|Code generated .*DO NOT EDIT")

# 产物和凭据不能登记例外，所以只收名字本身就说得清的：build、coverage 也可能是正常的包名，
# 只在仓库根、子项目根或依赖清单旁边才算产物。
OUTPUT_ANYWHERE = {"node_modules", "dist", "__pycache__", "deriveddata", ".next"}
OUTPUT_IN_PROJECT = {"build", "coverage"}
MANIFESTS = {"package.json", "go.mod", "pyproject.toml", "setup.py", "Package.swift", "CMakeLists.txt",
             "build.gradle", "build.gradle.kts", "Cargo.toml", "pom.xml"}
TARGET_MANIFESTS = {"Cargo.toml", "pom.xml"}
PLACEHOLDERS = {".gitkeep", ".keep", ".gitignore"}
PRIVATE_KEY = re.compile(r".*\.(pem|p12|pfx|p8|key)$|id_(rsa|dsa|ecdsa|ed25519)$")

INLINE_LINK = re.compile(
    r"""(?<!\\)\]\(\s*(?:<([^<>\n]*)>|((?:\\.|[^\s()\\]|\((?:\\.|[^\s()\\])*\))+))"""
    r"""(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?\s*\)""")
LINK_DEFINITION = re.compile(
    r"""^ {0,3}\[(?!\^)[^\]\n]+\]:[ \t]*(?:<([^<>\n]*)>|(\S+))(?:[ \t]+(?:"[^"]*"|'[^']*'|\([^)]*\)))?[ \t]*$""", re.M)
HTML_LINK = re.compile(r"""<(?:a|img|source)\b[^>]*?\s(?:href|src)\s*=\s*["']([^"'\n]+)["']""", re.I)


def fail(message):
    print(message, file=sys.stderr)
    sys.exit(2)


def under(path, roots):
    """path 是 roots 里的某一项，或在它下面。"""
    return any(path == root or path.startswith(root + "/") for root in roots)


def parents(path):
    """从近到远列出上级目录，不含仓库根。"""
    while "/" in path:
        path = path.rsplit("/", 1)[0]
        yield path


def is_markdown(path):
    return path.lower().endswith((".md", ".markdown"))


def strip_code(text):
    """去掉代码和注释，保留换行，行号才对得上。"""
    lines, fence = [], None
    for line in text.split("\n"):
        mark = re.match(r"[ \t>]*(?:(?:[-*+]|\d+[.)])[ \t]+)?(`{3,}|~{3,})(.*)$", line)
        if fence:
            if mark and mark[1].startswith(fence) and not mark[2].strip():
                fence = None
            line = ""
        elif mark and not (mark[1][0] == "`" and "`" in mark[2]):
            fence, line = mark[1], ""
        lines.append(line)

    def blank(match):
        return "\n" * match[0].count("\n")

    text = re.sub(r"(?<![\\`])(`+)(?!`)(?:(?!\n[ \t]*\n).)+?(?<!`)\1(?!`)", blank, "\n".join(lines), flags=re.S)
    return re.sub(r"<!--.*?-->", blank, text, flags=re.S)


class Repo:
    def __init__(self, directory):
        if not os.path.isdir(directory):
            fail(f"目录不存在: {directory}")
        top = os.fsdecode(self.git(directory, "rev-parse", "--show-toplevel")).rstrip("\n")
        if not top or not os.path.samefile(top, directory):
            fail(f"不是 Git 仓库的根目录: {directory}；请改用 {top}")
        self.root = top
        self.indexed = {}  # 路径 → 模式
        for record in self.git(top, "ls-files", "--stage", "-z").split(b"\0"):
            if record:
                info, path = record.split(b"\t", 1)
                self.indexed[os.fsdecode(path)] = info[:6].decode()
        # 工作区里已删、还没暂存的，按已删算
        self.files = {p: mode for p, mode in self.indexed.items() if os.path.lexists(os.path.join(top, p))}
        self.dirs = {d for p in self.files for d in parents(p)}
        # 子模块和软链接下面的内容不在索引里，没法核对
        self.opaque = {p for p, mode in self.files.items() if mode in ("160000", "120000")}

    @staticmethod
    def git(directory, *args):
        try:
            result = subprocess.run(["git", "-C", directory, *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        except FileNotFoundError:
            fail("找不到 git")
        if result.returncode:
            fail(f"不是 Git 仓库，或 Git 无法读取: {directory}\n{os.fsdecode(result.stderr).strip()}")
        return result.stdout

    def read(self, path):
        with open(os.path.join(self.root, path), encoding="utf-8-sig", errors="replace") as file:
            return file.read()

    def is_dir(self, path):
        return path in self.dirs or self.files.get(path) == "160000"

    def exists(self, path):
        return path == "." or path in self.files or path in self.dirs or under(path, self.opaque)


def load_config(repo):
    """返回 (形状, 源码目录, [(例外路径, 理由)])。"""
    def strings(value):
        return isinstance(value, list) and all(isinstance(item, str) for item in value)

    def only(item, allowed, where):
        unknown = sorted(item.keys() - allowed)
        if unknown:
            fail(f"{CONFIG}: {where}有未知字段 {'、'.join(unknown)}；可用的是 {'、'.join(sorted(allowed))}")

    def clean(path):
        result = posixpath.normpath(path) if path.strip() else "."
        if result in (".", "..") or result.startswith(("/", "../")) or "\\" in path:
            fail(f"{CONFIG}: 路径要写成仓库内的相对路径，不能是整个仓库: {path!r}")
        return result

    try:
        data = json.loads(repo.read(CONFIG))
    except ValueError as error:
        fail(f"{CONFIG}: 不是有效的 JSON: {error}")
    if not isinstance(data, dict):
        fail(f"{CONFIG}: 最外层应为对象，如 {EXAMPLE}")
    only(data, {"shape", "source", "exceptions"}, "")
    if data.get("shape") not in ("single", "multi"):
        fail(f"{CONFIG}: shape 应为 single 或 multi")
    source, exceptions = data.get("source", []), data.get("exceptions", [])
    if not strings(source):
        fail(f"{CONFIG}: source 应为路径的列表")
    if not isinstance(exceptions, list):
        fail(f"{CONFIG}: exceptions 应为列表")
    entries = []
    for item in exceptions:
        if not isinstance(item, dict):
            fail(f"{CONFIG}: exceptions 的每一项应为带 path 和 reason 的对象")
        only(item, {"path", "reason"}, "exceptions ")
        if not isinstance(item.get("path"), str) or not isinstance(item.get("reason") or "", str):
            fail(f"{CONFIG}: exceptions 的 path 和 reason 应为文字")
        entries.append((clean(item["path"]), (item.get("reason") or "").strip()))
    return data["shape"], [clean(path) for path in source], entries


class Checker:
    def __init__(self, repo):
        self.repo = repo
        self.found = []
        self.shape, self.source, entries = "single", [], []
        if CONFIG in repo.files:
            self.shape, self.source, entries = load_config(repo)
        elif os.path.lexists(os.path.join(repo.root, CONFIG)):
            self.warn(CONFIG, f"还没加入 Git，这次没有读取；先运行 git add {CONFIG}")
        else:
            self.warn(CONFIG, f"没有登记文件，按 single、没有源码目录检查；新建它来登记，如 {EXAMPLE}")
        self.check_config(entries)
        self.exempt = {path for path, reason in entries if reason}
        blocked = self.check_forbidden()
        # 根目录的点文件和点目录只受产物和凭据约束
        self.files = sorted(p for p in repo.files
                            if p not in blocked and not p.startswith(".") and not under(p, self.exempt))
        self.texts = [p for p in self.files if repo.files[p] != "160000"]

    def error(self, path, problem, advice):
        self.found.append((path, "错误", f"{problem}；{advice}"))

    def warn(self, path, problem):
        self.found.append((path, "提醒", problem))

    def run(self):
        self.check_root()
        self.check_agents()
        self.check_docs()
        self.check_links()
        self.check_size()
        self.check_specs()
        return sorted(set(self.found))

    def check_config(self, entries):
        for path, reason in entries:
            if not reason:
                self.error(path, "例外没写理由，不生效", f"在 {CONFIG} 里补上 reason")
            if not self.repo.exists(path):
                self.error(path, "登记的例外已不存在，或没加入 Git", f"从 {CONFIG} 的 exceptions 里删掉")
        for path in self.source:
            if not self.repo.exists(path):
                self.error(path, "登记的源码目录已不存在，或没加入 Git", f"从 {CONFIG} 的 source 里删掉")
            elif not self.repo.is_dir(path):
                self.error(path, "source 只能登记目录", "单个文件改为登记到 exceptions 并写理由")

    def check_forbidden(self):
        """产物和凭据。只看路径，不读内容；看整个索引，工作区里删了但还没暂存的也算。"""
        manifests = {}
        for path in self.repo.indexed:
            parent, name = posixpath.split(path)
            manifests.setdefault(parent, set()).add(name)
        projects = {"", *(self.source if self.shape == "multi" else [])}
        blocked = set()

        def output_dir(path):
            for folder in reversed(list(parents(path))):
                parent, name = posixpath.split(folder)
                name, beside = name.lower(), manifests.get(parent, set())
                if name in OUTPUT_ANYWHERE or name == "target" and beside & TARGET_MANIFESTS:
                    return folder
                if name in OUTPUT_IN_PROJECT and (parent in projects or beside & MANIFESTS):
                    return folder
            return None

        for path in self.repo.indexed:
            name = posixpath.basename(path).lower()
            folder = output_dir(path)
            if name == ".env" or name.startswith(".env.") and name != ".env.example":
                self.error(path, "环境变量文件已入库", "用 git rm --cached 移出并写进 .gitignore，更换里面的凭据；只提交 .env.example")
            elif PRIVATE_KEY.match(name):
                self.error(path, "私钥或证书文件已入库", "用 git rm --cached 移出并写进 .gitignore，更换这份密钥")
            elif folder and name not in PLACEHOLDERS:
                self.error(folder, "编译产物或依赖目录已入库", "用 git rm -r --cached 移出并写进 .gitignore")
            else:
                continue
            blocked.add(path)
        return blocked

    def check_root(self):
        for entry in sorted({p.split("/")[0] for p in self.files if not under(p, self.source)}):
            if self.repo.is_dir(entry):
                if not any(fnmatchcase(entry, pattern) for pattern in ROOT_DIRS):
                    self.error(entry, "根目录不允许的目录", f"源码目录登记到 {CONFIG} 的 source，其他内容移到 docs/、scripts/ 等归处")
            elif not (any(fnmatchcase(entry, pattern) for pattern in ROOT_FILES)
                      or entry == "main.go" and self.shape == "single"):
                self.error(entry, "根目录不允许的文件", f"移到 docs/、scripts/ 等归处，必须留下的登记到 {CONFIG} 的 exceptions 并写理由")

    def check_agents(self):
        for path in self.texts:
            name = posixpath.basename(path)
            if name == "CLAUDE.md":
                linked = self.repo.files[path] == "120000"
                if linked or self.repo.read(path).strip() != "@AGENTS.md":
                    self.error(path, "内容不是一行 @AGENTS.md", "把约定并入同目录的 AGENTS.md，这里只留 @AGENTS.md")
            elif name == "AGENTS.md" and path not in self.repo.opaque:
                lines = len(self.repo.read(path).splitlines())
                if lines > MAX_AGENTS_LINES:
                    self.warn(path, f"{lines} 行，超过 {MAX_AGENTS_LINES} 行，把细节移到 docs/")

    def links(self, doc):
        """返回 [(行号, 原文, 仓库内路径)]，只含指向仓库内的相对链接。"""
        text, found = strip_code(self.repo.read(doc)), []
        for pattern in (INLINE_LINK, LINK_DEFINITION, HTML_LINK):
            for match in pattern.finditer(text):
                link = next((group for group in match.groups() if group), "")
                target = html.unescape(link)
                if pattern is not HTML_LINK:
                    target = re.sub(r"\\([!-/:-@\[-`{-~])", r"\1", target)
                if re.match(r"[a-zA-Z][a-zA-Z0-9+.-]*:|/", target):
                    continue
                target = unquote(re.split(r"[#?]", target)[0])
                if not target:
                    continue
                target = posixpath.normpath(posixpath.join(posixpath.dirname(doc), target))
                if target != ".." and not target.startswith("../"):
                    found.append((text.count("\n", 0, match.start()) + 1, link, target))
        return found

    def check_docs(self):
        index = "docs/README.md"
        readable = index in self.repo.files and index not in self.repo.opaque
        linked = {target for _, _, target in self.links(index)} if readable else set()
        for path in self.files:
            if not path.startswith("docs/") or path == index or not is_markdown(path):
                continue
            if path not in linked and not any(d in linked for d in parents(path) if d != "docs"):
                self.error(path, f"没有被 {index} 链接", f"在 {index} 里加一行链接和说明" if readable else f"新建 {index} 并链接它")

    def check_links(self):
        for doc in self.texts:
            if not is_markdown(doc) or doc in self.repo.opaque or "/" in doc and not doc.startswith("docs/"):
                continue
            for line, link, target in self.links(doc):
                if self.repo.exists(target):
                    continue
                if os.path.exists(os.path.join(self.repo.root, target)):
                    self.error(doc, f"第 {line} 行的链接目标没加入 Git，或大小写不一致: {link}", "加入 Git，或改正链接")
                else:
                    self.error(doc, f"第 {line} 行的链接失效: {link}", "改成现在的路径，或删掉链接")

    def check_size(self):
        sources = [p for p in self.texts if p.endswith(SOURCE_EXT) and p not in self.repo.opaque]
        for folder, count in Counter(posixpath.dirname(p) or "." for p in sources).items():
            if count > MAX_DIR_FILES:
                self.warn(folder, f"直接放了 {count} 个源码文件，超过 {MAX_DIR_FILES} 个，看是否混了多个功能")
        for path in sources:
            *folders, name = path.split("/")
            if TEST_FILE.match(name) or any(TEST_DIR.match(d) or d.lower() in LOCALE_DIRS for d in folders):
                continue
            lines = self.repo.read(path).split("\n")
            count = len(lines) - (lines[-1] == "")
            if count > MAX_FILE_LINES and not GENERATED.search("\n".join(lines[:20])):
                self.warn(path, f"{count} 行，超过 {MAX_FILE_LINES} 行，看是否混了多个职责")

    def check_specs(self):
        for path in self.texts:
            parts = path.split("/")
            if len(parts) != 3 or parts[0] != "specs" or parts[2] != "spec.md" or path in self.repo.opaque:
                continue
            state = re.search(r"^[ \t*]*状态[*]*[：:][ \t*]*(\S+)", strip_code(self.repo.read(path)), re.M)
            if not state or not state[1].startswith("已完成"):
                continue
            folder = posixpath.dirname(path)
            left = [f"{name}/" for name in ("tasks", "reports", "refs")
                    if any(p.startswith(f"{folder}/{name}/") for p in self.files)]
            if left:
                self.warn(folder, f"已完成，但还有 {'、'.join(left)}，长期规则并入 docs/ 后清理")


def main():
    for stream in (sys.stdout, sys.stderr):
        stream.reconfigure(encoding="utf-8", errors="backslashreplace")
    args = sys.argv[1:]
    if args in (["-h"], ["--help"]):
        print(__doc__.strip())
        return 0
    if len(args) > 1 or args and args[0].startswith("-"):
        fail(f"用法: python3 {os.path.basename(sys.argv[0])} [仓库目录]")
    try:
        found = Checker(Repo(args[0] if args else ".")).run()
    except OSError as error:
        fail(f"读取失败: {error}")
    for path, level, message in found:
        # 路径里的换行等控制字符转义，保证一个问题一行
        print(re.sub(r"[\x00-\x1f\x7f]", lambda c: repr(c[0])[1:-1], f"{level} {path}: {message}"))
    errors = sum(level == "错误" for _, level, _ in found)
    print(f"合计: {errors} 个错误，{len(found) - errors} 个提醒")
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
