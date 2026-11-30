#!/usr/bin/env python3
"""Compile the real Java generator and independently verify arithmetic/profile boundaries."""
import ast
from fractions import Fraction
import json
from pathlib import Path
import re
import subprocess

ROOT = Path(__file__).resolve().parents[1]
BUILD = ROOT / 'android/build/graded-math-checks'
JAR = ROOT / 'android/build/test-lib/json-20240303.jar'
JAVA = ROOT / 'android/app/src/main/java/com/lx04/study'
BUILD.mkdir(parents=True, exist_ok=True)
if not JAR.exists():
    raise SystemExit('Missing local test dependency: android/build/test-lib/json-20240303.jar')
HARNESS = r'''
import com.lx04.study.*;
import org.json.*;
public final class GradeMathCheck {
    static void check(boolean value,String message) { if(!value) throw new AssertionError(message); }
    public static void main(String[] args) throws Exception {
        check(GradeProfile.fromLegacy("primary_low","小学一年级")==1,"Chinese legacy year");
        check(GradeProfile.fromLegacy("primary_low","三年级")==3,"same-band real year");
        check(GradeProfile.fromLegacy("junior","初二")==8,"junior year");
        check(GradeProfile.fromLegacy("primary_high","6")==6,"numeric legacy year");
        check(GradeProfile.fromLegacy("junior","")==7,"legacy fallback");
        check(!GradeProfile.key(1,"first").equals(GradeProfile.key(1,"second")),"semester isolation");
        check(!GradeProfile.key(1,"first").equals(GradeProfile.key(3,"first")),"year isolation");
        check(GradeProfile.label(1,"first").equals("一年级 · 上学期"),"label term");
        check(GradeProfile.normalizeGrade(-1)==1,"safe year default");
        for(int year=0;year<=9;year++) for(String term:new String[]{"first","second","all"}) for(String diff:new String[]{"easy","standard","hard"}) {
            for(int run=0;run<2;run++) {
                JSONArray qs=GradeMath.generate(year,term,30,diff);
                check(qs.length()==30,"count year="+year+" term="+term+" diff="+diff);
                check(MathPractice.isUsableQuiz(qs),"client answer/options contract");
                JSONObject result=new JSONObject();result.put("year",year);result.put("term",term);result.put("difficulty",diff);result.put("questions",qs);
                System.out.println(result.toString());
            }
        }
        for(int count:new int[]{-1,0,31}) check(GradeMath.generate(1,"first",count,"hard").length()==10,"invalid count default");
    }
}
'''
(BUILD / 'GradeMathCheck.java').write_text(HARNESS)
subprocess.run(['javac', '--release', '8', '-Xlint:-options', '-cp', str(JAR), '-d', str(BUILD)] + [str(JAVA / n) for n in ['GradeProfile.java', 'GradeMath.java', 'MathPractice.java']] + [str(BUILD / 'GradeMathCheck.java')], check=True)
result = subprocess.run(['java', '-cp', f'{BUILD}:{JAR}', 'GradeMathCheck'], check=True, text=True, capture_output=True)


def arithmetic(source):
    """Evaluate only numbers and basic arithmetic with exact fractions."""
    def value(node):
        if isinstance(node, ast.Expression):
            return value(node.body)
        if isinstance(node, ast.Constant) and isinstance(node.value, (int, float)):
            return Fraction(str(node.value))
        if isinstance(node, ast.UnaryOp) and isinstance(node.op, ast.USub):
            return -value(node.operand)
        if isinstance(node, ast.BinOp):
            a, b = value(node.left), value(node.right)
            if isinstance(node.op, ast.Add): return a + b
            if isinstance(node.op, ast.Sub): return a - b
            if isinstance(node.op, ast.Mult): return a * b
            if isinstance(node.op, ast.Div): return a / b
        raise AssertionError(f'Unexpected math expression: {source}')
    return value(ast.parse(source, mode='eval'))


def expected(expression):
    m = re.fullmatch(r'当 x=(-?\d+)，(-?\d+)x([+-]\d+) = \?', expression)
    if m:
        x, a, b = map(int, m.groups()); return Fraction(a * x + b)
    m = re.fullmatch(r'x\^(\d+) × x\^(\d+) = x\^\?', expression)
    if m: return Fraction(sum(map(int, m.groups())))
    m = re.fullmatch(r'解方程: (-?\d+)x ([+-]) (\d+) = (-?\d+)', expression)
    if m:
        a, sign, b, rhs = m.groups(); return Fraction(int(rhs) - (int(b) if sign == '+' else -int(b)), int(a))
    m = re.fullmatch(r'(\d+) : (\d+) = x : (\d+)，x = \?', expression)
    if m:
        a, b, rhs = map(int, m.groups()); return Fraction(a * rhs, b)
    m = re.fullmatch(r'(\d+) 的 (\d+)% 是多少？', expression)
    if m:
        a, b = map(int, m.groups()); return Fraction(a*b, 100)
    m = re.fullmatch(r'(\d+)/(\d+) ([+\-×÷]) (\d+)/(\d+) = \?', expression)
    if m:
        a, b, op, c, d = m.groups(); left, right = Fraction(int(a), int(b)), Fraction(int(c), int(d))
        return {'+': lambda: left+right, '-': lambda: left-right, '×': lambda: left*right, '÷': lambda: left/right}[op]()
    return arithmetic(expression.removesuffix(' = ?').replace('×', '*').replace('÷', '/'))


def verify_difficulty(year, term, diff, index, q):
    expr, answer = q['expression'], q['answer']
    easy, hard = diff == 'easy', diff == 'hard'
    case = (year, term, diff, index, expr)
    mixed = re.fullmatch(r'(\d+) \+ (\d+) - (\d+) = \?', expr)
    if hard and index % 3 == 0:
        if 1 <= year <= 3:
            assert mixed, case
        if year == 4 and term == 'first':
            assert re.fullmatch(r'\(\d+ \+ \d+\) × \d+ = \?', expr), case
    if mixed and hard and 1 <= year <= 3:
        a, b, c = map(int, mixed.groups())
        cap = {1: 20 if term == 'first' else 100, 2: 100, 3: 10000}[year]
        floor = cap * 3 // 4 if year == 1 else cap // 2
        assert min(a, b, c) >= 1 and floor <= a + b <= cap, case

    if year <= 2:
        regular = re.fullmatch(r'(\d+) ([+\-×÷]) (\d+) = \?', expr)
        if regular:
            a, op, b = regular.groups()
            a, b = int(a), int(b)
            if op in ('+', '-'):
                total = a + b if op == '+' else a
                bands = {0: ((0, 5), (6, 8), (9, 10)),
                         1: ((0, 10), (11, 20), (15, 20)) if term == 'first' else ((0, 20), (21, 100), (75, 100)),
                         2: ((0, 20), (21, 100), (50, 100))}
                low, high = bands[year][('easy', 'standard', 'hard').index(diff)]
                assert low <= total <= high and (easy or min(a, b) >= 1), case
            else:
                operands = [a if op == '×' else int(answer), b]
                assert all(1 <= v <= (5 if easy else 9) for v in operands), case
                if not easy:
                    assert (min(operands) if hard else max(operands)) >= 6, case

    if year == 4 and term != 'first':
        decimal = re.fullmatch(r'(\d+(?:\.\d+)?) ([+\-]) (\d+(?:\.\d+)?) = \?', expr)
        if decimal:
            left, op, right = decimal.groups()
            total = Fraction(left) + (Fraction(right) if op == '+' else 0)
            assert total <= Fraction(199 if easy else 9999 if hard else 999, 10), case
    if year in (5, 6):
        low, high = (2, 6) if easy else (7, 12) if hard else (4, 9)
        for denominator in re.findall(r'/(\d+)', expr):
            assert low <= int(denominator) <= high, case
    if year == 6 and (easy or hard):
        percent = re.fullmatch(r'(\d+) 的 (\d+)% 是多少？', expr)
        if percent:
            amount, rate = map(int, percent.groups())
            if easy:
                assert 10 <= amount <= 100 and amount % 10 == 0 and rate in (10, 20, 25, 50, 100), case
            else:
                assert 105 <= amount <= 500 and amount % 5 == 0 and rate in (5, 15, 35, 65, 75), case
        ratio = re.fullmatch(r'(\d+) : (\d+) = x : (\d+)，x = \?', expr)
        if ratio:
            a, b, rhs = map(int, ratio.groups())
            assert rhs % b == 0, case
            if easy:
                assert 1 <= a <= 5 and 1 <= b <= 5 and 2 <= rhs // b <= 5, case
            else:
                assert 6 <= a <= 12 and 6 <= b <= 12 and 5 <= rhs // b <= 10, case

    if year == 7 and (easy or hard):
        operation = re.fullmatch(r'\(?(-?\d+)\)? ([×÷]) \(?(-?\d+)\)? = \?', expr)
        if operation:
            left, op, right = operation.groups()
            a, b = int(left), int(right)
            if op == '×':
                assert (max(abs(a), abs(b)) <= 5 if easy else 6 <= a <= 12 and -12 <= b <= -6), case
            else:
                x = int(answer)
                assert (1 <= abs(b) <= 5 and 1 <= x <= 6 if easy else -9 <= b <= -5 and -12 <= x <= -6), case
        equation = re.fullmatch(r'解方程: (\d+)x ([+-]) (\d+) = -?\d+', expr)
        if equation:
            coeff, sign, constant = equation.groups()
            a, b, x = int(coeff), int(sign + constant), int(answer)
            assert (1 <= a <= 4 and abs(b) <= 10 and abs(x) <= 6 if easy
                    else 5 <= a <= 8 and -20 <= b <= -8 and -12 <= x <= -6), case
    if year == 8:
        power = re.fullmatch(r'x\^(\d+) × x\^(\d+) = x\^\?', expr)
        if power:
            low, high = (1, 4) if easy else (5, 8) if hard else (1, 8)
            assert all(low <= n <= high for n in map(int, power.groups())), case
        linear = re.fullmatch(r'当 x=(-?\d+)，(\d+)x([+-]\d+) = \?', expr)
        if linear and (easy or hard):
            x, a, b = map(int, linear.groups())
            assert (1 <= a <= 5 and 0 <= b <= 10 and 0 <= x <= 6 if easy
                    else 6 <= a <= 12 and -20 <= b <= -6 and -9 <= x <= -4), case
    if year == 9:
        a, b = map(int, answer.split(' 或 '))
        if hard:
            assert -20 <= a < 0 < b <= 20, case
        else:
            assert (1 <= a < b <= 9 if easy else 4 <= a < b <= 12), case


checked = 0
for line in result.stdout.splitlines():
    run = json.loads(line)
    year, term, diff = run['year'], run['term'], run['difficulty']
    seen = set()
    for index, q in enumerate(run['questions']):
        expr, answer, options = q['expression'], q['answer'], q['options']
        assert expr not in seen, (run, 'duplicate question')
        seen.add(expr)
        assert len(options) == len(set(options)) == 3 and options.count(answer) == 1, q
        if year == 9:
            m = re.fullmatch(r'x²([+-]\d+)x([+-]\d+)=0，x=\?', expr)
            assert m, q
            b, c = map(int, m.groups())
            roots = list(map(int, answer.split(' 或 ')))
            assert len(roots) == len(set(roots)) == 2, q
            assert all(x*x + b*x + c == 0 for x in roots), q
        else:
            assert expected(expr) == Fraction(answer), (year, term, diff, q)
        if year <= 1:
            limit = (5 if diff == 'easy' else 10) if year == 0 else ((10 if diff == 'easy' else 20) if term == 'first' else (20 if diff == 'easy' else 100))
            assert re.fullmatch(r'\d+ [+-] \d+(?: - \d+)? = \?', expr), (year, term, diff, q)
            assert all(0 <= int(v) <= limit for v in re.findall(r'\d+', expr)), (year, term, diff, q)
            assert 0 <= Fraction(answer) <= limit, q
            if expr.count(' - ') and ' + ' in expr:
                a, b, c = map(int, re.findall(r'\d+', expr)); assert a+b <= limit, q
        if year == 2:
            if term == 'first': assert '÷' not in expr, q
            if '×' in expr: assert all(int(v) <= 9 for v in re.findall(r'\d+', expr)), q
        if year == 3 and term == 'first' and '×' in expr:
            a,b = map(int,re.findall(r'\d+',expr)); assert min(a,b) <= 9 and max(a,b) <= 999, q
        if year == 6: assert '/' in expr or '%' in expr or ':' in expr, q
        if year == 8: assert expr.startswith(('当 x=', 'x^')), q
        verify_difficulty(year, term, diff, index, q)
        checked += 1
print(f'PASS: {checked} offline questions across 10 years × 3 semesters × 3 levels; verified arithmetic, grade limits, difficulty bands and mixed-operation cadence.')
