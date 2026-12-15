#!/usr/bin/env python3
"""Differential test for gopwt.

Generates random assertions whose result depends on evaluation order, runs
them with plain `go test` and with `go tool gopwt test`, and compares what
each run observed: pass/fail, the order of calls, the final state and any
panic. Assertions are expected to fail. This script fails if the runs differ
or if it cannot verify the comparison.

Run from the root of a module that has gopwt registered as a tool
(the gopwt repository itself works):

    python3 difftest.py                       # one run, seed 1
    python3 difftest.py --seeds 1-20          # twenty runs
    python3 difftest.py --seed 7 -- -race     # extra go test flags after --
    python3 difftest.py --seed 7 -- '-gcflags=all=-N -l'
    GOAMD64=v3 python3 difftest.py            # environment is passed through

Each seed uses a fresh ./_difftest-* directory. Use --keep to inspect
the generated packages after the run.
"""

import argparse
from pathlib import Path
import random
import re
import shutil
import subprocess
import sys
import tempfile

FILE = "difftest_test.go"

# Operands that read state. Each of them can be changed by one of the
# functions below, so reading it before or after a call gives another value.
LEAVES = [
    "n", "m", "xs[0]", "xs[1]", "len(xs)", 'mp["k"]', "s.a", "s.b", "*p",
    "arr[0]", "iv.(int)", "xs[1:][0]", "int(int64(n))", "q.a", "1", "2", "3",
]

STATE = [
    'trace := ""',
    'tr := func(s string) { trace += s + " " }',
    "n, m := 1, 2",
    "xs := []int{10, 20, 30}",
    'mp := map[string]int{"k": 5}',
    "s, arr := big{1, 2, 3}, [3]int{4, 5, 6}",
    "q := &big{7, 8, 9}",
    "p := &n",
    "var iv any = 7",
    "o := &obj{k: 1}",
    'f := func() int { tr("f"); n += 10; xs[0]++; s.a += 100; iv = 8; q.a++; return 1 }',
    'g := func() int { tr("g"); m -= 2; xs = append([]int{40}, xs[1:]...); delete(mp, "k"); arr[0]++; p = &m; return 0 }',
    'h := func(x int) int { tr("h"); n++; return x * 2 }',
    'add := func(a, b int) int { tr("add"); return a + b }',
    'sum := func(v ...int) int { tr("sum"); t := 0; for _, x := range v { t += x }; return t }',
    'anyLen := func(v ...any) int { tr("anyLen"); return len(fmt.Sprint(v...)) }',
    'mkAny := func() any { tr("mkAny"); s.a++; iv = 9; q = &big{}; return big{1, 2, 3} }',
    'msg := func() string { tr("msg"); n = 77; s.b = 55; xs[1] = 66; return "m" }',
    "keep := func(dst *int, v int) bool { *dst = v; return true }",
    "_, _, _, _, _, _, _, _ = f, g, h, add, sum, anyLen, mkAny, msg",
    "_, _, _, _, _, _, _, _, _, _, _ = n, m, xs, mp, s, arr, q, p, iv, keep, o",
]

# One value and one function that changes it. The compiler treats such a
# variable differently from one that several closures write, so this family
# finds differences the larger state above cannot. Every combination is
# generated in every run; the random cases follow.
SINGLE = [
    # (initial value, statement that changes v, value returned by mk, type)
    ("big{1, 2, 3}", "v.a++", "big{1, 2, 3}", "big"),
    ("[3]int{1, 2, 3}", "v[0]++", "[3]int{1, 2, 3}", "[3]int"),
    ("1000", "v++", "1000", "int"),
    ('"a"', 'v += "b"', '"a"', "string"),
    ("any(1000)", "v = 2000", "1000", "any"),
]


class Generator:
    def __init__(self, seed):
        self.rnd = random.Random(seed)

    def expr(self, depth):
        rnd, r = self.rnd, self.rnd.random()
        if depth <= 0 or r < 0.30:
            return rnd.choice(LEAVES)
        if r < 0.42:
            return "f()"
        if r < 0.50:
            return "g()"
        if r < 0.60:
            return "h(%s)" % self.expr(depth - 1)
        if r < 0.72:
            return "add(%s, %s)" % (self.expr(depth - 1), self.expr(depth - 1))
        if r < 0.78:
            return "sum(%s, %s, %s)" % tuple(self.expr(depth - 1) for _ in range(3))
        if r < 0.84:
            first = rnd.choice(["s", "arr", "n", "xs", "iv", self.expr(depth - 1)])
            return "anyLen(%s, %s)" % (first, self.expr(depth - 1))
        if r < 0.88:
            return "o.get(%s, %s)" % (self.expr(depth - 1), self.expr(depth - 1))
        op = rnd.choice(["+", "-", "*", "+", "/", "%"])
        if op in "/%":
            # The divisor is sometimes zero: the panic must stay in place too.
            return "(%s) %s (%s)" % (self.expr(depth - 1), op, rnd.choice(["2", "m", "g()", "xs[2]-30"]))
        return "(%s %s %s)" % (self.expr(depth - 1), op, self.expr(depth - 1))

    def cond(self, depth):
        rnd, r = self.rnd, self.rnd.random()
        if depth > 0 and r < 0.18:
            return "(%s) %s (%s)" % (self.cond(depth - 1), rnd.choice(["&&", "||"]), self.cond(depth - 1))
        if r < 0.26:
            return "same(%s, %s)" % (rnd.choice(["s", "arr", "iv", "n"]), rnd.choice(["mkAny()", "iv", "f()"]))
        if r < 0.38:
            # A concrete value against an interface needs an implicit conversion.
            left = rnd.choice(["s", "s", "arr", "iv", "q", "*q", "n", "xs[0]", 'mp["k"]'])
            right = rnd.choice(["mkAny()", "mkAny()", "box(f())", "box(s)", "iv"])
            op = rnd.choice(["==", "!="])
            return "%s %s %s" % ((left, op, right) if rnd.random() < 0.6 else (right, op, left))
        return "%s %s %s" % (self.expr(depth), rnd.choice(["==", "!=", "<", ">=", "=="]), self.expr(depth))

    def message(self):
        r = self.rnd.random()
        if r < 0.45:
            return ""
        if r < 0.65:
            return ", msg()"
        if r < 0.85:
            return ', fmt.Sprint("n=", n)'
        return ", msg(), fmt.Sprint(s)"

    def general(self, i):
        """An assertion over the shared state, in one of three layouts."""
        cond, msg, kind = self.cond(3), self.message(), self.rnd.random()
        if kind < 0.70:
            stmt = ["assert.OK(t, %s%s)" % (cond, msg)]
        elif kind < 0.80:
            stmt = ["assert.Require(t, %s%s)" % (cond, msg)]
        elif kind < 0.88:
            stmt = ["if assert.OK(t, %s%s); n > 0 {" % (cond, msg), '\ttr("body")', "}"]
        elif kind < 0.94:
            stmt = ['func() { defer assert.OK(t, %s%s); tr("before-return") }()' % (cond, msg)]
        else:
            stmt = ["var res int",
                    "assert.OK(t, keep(&res, %s)%s)" % (self.expr(3), msg),
                    'tr(fmt.Sprint("res=", res))']
        # Describe pointer targets by value or identity, never by address.
        state_fmt = 'trace=[%s] n=%d m=%d s=%v xs=%v arr=%v mp=%v q=%v pIsN=%v iv=%v'
        state_args = 'trace, n, m, s, xs, arr, mp, *q, p == &n, iv'
        report_all = [
            "defer func() {",
            "\tr := recover()",
            '\tfmt.Printf("observed %03d %s panic=%%v\\n", %s, r)' % (i, state_fmt, state_args),
            "}()",
        ]
        report_panic = [
            "defer func() {",
            # Require can skip the final print via Goexit. Keep the other
            # state out of this defer so the third layout stays distinct.
            "\tif r := recover(); r != nil || t.Skipped() {",
            '\t\tfmt.Printf("observed %03d trace=[%%s] panic=%%v\\n", trace, r)' % i,
            "\t}",
            "}()",
        ]
        # 0: state outside the subtest (captured by an escaping closure)
        # 1: state in the same function, also read by a deferred function
        # 2: state in the same function, not referenced by any defer
        layout = i % 3
        outer = STATE if layout == 0 else []
        inner = [] if layout == 0 else list(STATE)
        inner += report_panic if layout == 2 else report_all
        inner += stmt
        if layout == 2:
            inner.append('fmt.Printf("observed %03d %s\\n", %s)' % (i, state_fmt, state_args))
        return outer, inner, " ".join(x.strip() for x in stmt)

    def single(self, name, kind, returns, form, msg):
        """One value, one function that changes it, one comparison."""
        init, change, result, _ = kind
        inner = [
            'trace := ""',
            "v := %s" % init,
            'mk := func() %s { trace += "mk "; %s; return %s }' % (returns, change, result),
        ]
        if "note()" in msg:
            inner.append('note := func() string { trace += "note "; %s; return "m" }' % change)
        if form == "show":
            stmt = "assert.OK(t, keepStr(&res, fmt.Sprint(v, mk()))%s)" % msg
            inner += ['res := ""', stmt,
                      'fmt.Printf("observed %s trace=[%%s] v=%%v res=%%q\\n", trace, v, res)' % name]
        else:
            stmt = "assert.OK(t, %s%s)" % (form, msg)
            inner += [stmt, 'fmt.Printf("observed %s trace=[%%s] v=%%v\\n", trace, v)' % name]
        return [], inner, "v := %s; mk returns %s; %s" % (init, returns, stmt)

    def singles(self):
        """Every combination: the family is small and each one is a known risk."""
        forms = ["v == mk()", "mk() == v", "v != mk()", "mk() != v", "same(v, mk())", "same(mk(), v)", "show"]
        messages = ["", ', fmt.Sprint("m")', ", note()"]
        n = 0
        for kind in SINGLE:
            for returns in sorted({"any", kind[3]}):
                for form in forms:
                    for msg in messages:
                        yield self.single("s%03d" % n, kind, returns, form, msg)
                        n += 1

    def source(self, count, assert_path):
        lines = [
            "// Code generated by difftest.py. DO NOT EDIT.",
            "",
            "package difftest",
            "",
            "import (",
            '\t"fmt"',
            '\t"testing"',
            "",
            '\t"%s"' % assert_path,
            ")",
            "",
            "type big struct{ a, b, c int }",
            "type obj struct{ k int }",
            "",
            "func (o *obj) get(a, b int) int { return o.k + a - b }",
            "func same(a, b any) bool { return a == b }",
            "func box(v any) any { return v }",
            "func keepStr(dst *string, v string) bool { *dst = v; return true }",
            "",
            "func TestDiff(t *testing.T) {",
            # Passing each case to a helper matters: the compiler makes other
            # choices for a function literal that is called where it is written.
            "\trun := func(name string, f func(t *testing.T)) {",
            "\t\tok := t.Run(name, f)",
            '\t\tfmt.Printf("observed %s pass=%v\\n", name, ok)',
            "\t}",
        ]
        statements = {}
        cases = [("s%03d" % k, c) for k, c in enumerate(self.singles())]
        cases += [("%03d" % i, self.general(i)) for i in range(count)]
        for name, (outer, inner, stmt) in cases:
            statements[name] = stmt
            if outer:
                # State shared with the subtest through an enclosing function.
                lines.append("\tfunc() {")
                lines += ["\t\t" + x for x in outer]
                lines.append('\t\trun("%s", func(t *testing.T) {' % name)
                lines += ["\t\t\t" + x for x in inner]
                lines += ["\t\t})", "\t}()"]
            else:
                lines.append('\trun("%s", func(t *testing.T) {' % name)
                lines += ["\t\t" + x for x in inner]
                lines.append("\t})")
        lines += ["}", ""]
        return "\n".join(lines), statements


def observed(output):
    cases = {}
    for line in output.splitlines():
        m = re.match(r"observed (\w+) (.*)", line)
        if m:
            cases.setdefault(m.group(1), []).append(m.group(2))
    return cases


def go(args, flags, directory):
    cmd = ["go"] + args + ["-count=1", "-vet=off"] + flags + ["./" + directory.name]
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)


def check_run(label, result, expected, instrumented):
    output = result.stdout
    cases = observed(output)
    # The fixed suite contains deliberate failures. A successful go test
    # would mean that it did not run all the expected assertions.
    if result.returncode != 1:
        raise ValueError(f"{label} exited with status {result.returncode}, expected 1")
    for line in output.splitlines():
        if "gopwt: compiling original sources" in line or "WARNING: DATA RACE" in line:
            raise ValueError(line)
    if cases.keys() != expected.keys():
        missing = sorted(expected.keys() - cases.keys())
        extra = sorted(cases.keys() - expected.keys())
        raise ValueError(f"{label} reported unexpected cases (missing {missing[:5]}, extra {extra[:5]})")
    for name, records in cases.items():
        if (len(records) != 2 or not records[0].startswith("trace=[")
                or records[1] not in ("pass=true", "pass=false")):
            raise ValueError(f"{label} has incomplete or duplicate output for {name}: {records}")
    diagram = re.search(r"^[ \t]+\|", output, re.M)
    if instrumented and not diagram:
        raise ValueError("instrumented run printed no diagram")
    if not instrumented and diagram:
        raise ValueError("plain run printed a diagram, check GOFLAGS for -toolexec")
    return cases


def run(seed, count, flags, assert_path, verbose, directory):
    source, statements = Generator(seed).source(count, assert_path)
    (directory / FILE).write_text(source, encoding="utf-8")
    label = "seed %d, %d cases%s" % (seed, len(statements), ", flags " + " ".join(flags) if flags else "")
    try:
        result = go(["test"], flags, directory)
        plain = check_run("plain", result, statements, False)
        result = go(["tool", "gopwt", "test"], flags, directory)
        power = check_run("gopwt", result, statements, True)
    except ValueError as exc:
        print(f"FAIL  {label}: {exc}\n{result.stdout[-1500:]}")
        return False

    differing = sorted(k for k in statements if plain[k] != power[k])
    if differing:
        print("FAIL  %s: %d differing" % (label, len(differing)))
        for k in differing[: None if verbose else 5]:
            print("  case %s: %s" % (k, statements[k]))
            for line in plain[k]:
                print("    plain: " + line)
            for line in power[k]:
                print("    gopwt: " + line)
        if len(differing) > 5 and not verbose:
            print("  ... %d more (use --verbose)" % (len(differing) - 5))
        return False
    passed = sum(1 for v in plain.values() if "pass=true" in v)
    panics = sum(1 for v in plain.values() if any("panic=" in l and "panic=<nil>" not in l for l in v))
    print("ok    %s: %d pass, %d fail, %d panic, all identical" % (label, passed, len(statements) - passed, panics))
    return True


def main():
    argv, flags = sys.argv[1:], []
    if "--" in argv:
        split = argv.index("--")
        argv, flags = argv[:split], argv[split + 1:]
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    group = ap.add_mutually_exclusive_group()
    group.add_argument("--seed", type=int, default=1)
    group.add_argument("--seeds", help="range of seeds, for example 1-20")
    ap.add_argument("--count", type=int, default=300, help="random assertions per run, after the fixed ones")
    ap.add_argument("--assert-path", default="github.com/ToQoz/gopwt/v3/assert")
    ap.add_argument("--keep", action="store_true", help="keep each generated package")
    ap.add_argument("--verbose", action="store_true", help="print every differing case")
    args = ap.parse_args(argv)

    if args.count < 0:
        ap.error("--count must be non-negative")
    seeds = [args.seed]
    if args.seeds is not None:
        match = re.fullmatch(r"(\d+)-(\d+)", args.seeds)
        if not match or int(match[1]) > int(match[2]):
            ap.error("--seeds requires an ascending range such as 1-20")
        seeds = range(int(match[1]), int(match[2]) + 1)
    if not Path("go.mod").is_file():
        sys.exit("run this from the root of a Go module that registers gopwt as a tool")

    success = True
    for seed in seeds:
        directory = Path(tempfile.mkdtemp(prefix=f"_difftest-{seed}-", dir="."))
        try:
            if not run(seed, args.count, flags, args.assert_path, args.verbose, directory):
                success = False
        finally:
            if args.keep:
                print(f"kept {directory.name}/{FILE}")
            else:
                shutil.rmtree(directory)
    sys.exit(0 if success else 1)


if __name__ == "__main__":
    main()
