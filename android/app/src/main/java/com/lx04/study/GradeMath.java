package com.lx04.study;

import org.json.JSONArray;
import org.json.JSONObject;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Random;
import java.util.Set;

/** Offline year/term foundation practice. Keep its policy aligned with graded_math.go. */
public final class GradeMath {
    private static final Random RNG = new Random();
    private GradeMath() {}
    private static final class Policy {
        int limit=20, factorA=9, factorB=9, divisor=9, quotient=9, decimalMax=999, denominator=12, rootMax=12;
        String[] kinds;
    }
    private static Policy policy(int year, String term, String diff) {
        Policy p=new Policy(); boolean easy="easy".equals(diff), hard="hard".equals(diff), first="first".equals(term);
        switch(year) {
        case 0: p.limit=easy?5:hard?10:8; p.kinds=new String[]{"add","sub"}; break;
        case 1:
            p.limit=first?(easy?10:20):(easy?20:100);
            p.kinds=hard?new String[]{"add","sub","add_sub"}:new String[]{"add","sub"}; break;
        case 2:
            p.limit=easy?20:100;
            if (easy) p.factorA=p.factorB=p.divisor=p.quotient=5;
            p.kinds=first?(hard?new String[]{"mul","add","sub","add_sub"}:new String[]{"mul","add","sub"}):(hard?new String[]{"mul","add","sub","div","add_sub"}:new String[]{"mul","add","sub","div"}); break;
        case 3:
            p.limit=easy?100:hard?10000:1000; p.factorA=easy?99:999;
            if(!first) {p.factorA=99; p.factorB=easy?9:99; p.quotient=99;}
            p.kinds=new String[]{"mul","add","sub","div","add_sub"}; break;
        case 4:
            p.limit=easy?10000:hard?1000000:100000; p.factorA=easy?99:999; p.factorB=easy?9:99; p.divisor=easy?9:99; p.quotient=99;
            p.decimalMax=easy?199:hard?9999:999;
            p.kinds=first?new String[]{"mul","div","add_sub","add_mul"}:new String[]{"decimal_add","decimal_sub","mul","div"}; break;
        case 5:
            p.decimalMax=easy?50:hard?199:99; p.denominator=easy?6:hard?12:9;
            p.kinds=first?new String[]{"decimal_mul","decimal_div","decimal_add","decimal_sub"}:new String[]{"fraction_add","fraction_sub","decimal_mul","decimal_div"}; break;
        case 6:
            p.denominator=easy?6:hard?12:9;
            p.kinds=first?new String[]{"fraction_mul","fraction_div","percent_of"}:new String[]{"fraction_mul","fraction_div","percent_of","ratio_missing"}; break;
        case 7: p.limit=easy?20:hard?100:50; p.kinds=new String[]{"add","sub","mul","div","equation"}; break;
        case 8: p.kinds=new String[]{"linear_eval","power_product"}; break;
        default: p.rootMax=easy?9:hard?20:12; p.kinds=new String[]{"quadratic"}; break;
        }
        return p;
    }
    public static JSONArray generate(int schoolGrade, String semester, int count, String difficulty) {
        int year=GradeProfile.normalizeGrade(schoolGrade); String term=GradeProfile.normalizeSemester(semester), diff=MathPractice.normalizeDifficulty(difficulty);
        if(count<1||count>30) count=10;
        Policy p=policy(year,term,diff); JSONArray out=new JSONArray(); Set<String> seen=new HashSet<>();
        for(int tries=0;out.length()<count&&tries<2000+count*50;tries++) {
            String kind=p.kinds[tries==0?0:RNG.nextInt(p.kinds.length)];
            if (MathPractice.HARD.equals(diff) && out.length() % 3 == 0) {
                if (year >= 1 && year <= 3) kind = "add_sub";
                else if (year == 4 && "first".equals(term)) kind = "add_mul";
            }
            add(out,seen,one(year,p,kind,diff),count);
        }
        // Preschool has the smallest pool. Finish with a finite sweep through
        // the same difficulty band if random sampling keeps finding duplicates.
        if (year == 0 && out.length() < count) {
            int minOperand = MathPractice.EASY.equals(diff) ? 0 : 1;
            for (int total = arithmeticFloor(year, p, diff); total <= p.limit && out.length() < count; total++) {
                for (int b = minOperand; b <= total && out.length() < count; b++) {
                    if (total - b >= minOperand) add(out, seen, addition(total - b, b, false), count);
                    add(out, seen, subtraction(total, b, false), count);
                }
            }
        }
        return out;
    }
    private static void add(JSONArray out,Set<String> seen,JSONObject q,int count) {
        if(q!=null&&out.length()<count&&seen.add(q.optString("expression"))) out.put(q);
    }
    private static JSONObject one(int year,Policy p,String kind,String diff) {
        int a,b,c,x;
        boolean easy = MathPractice.EASY.equals(diff);
        boolean hard = MathPractice.HARD.equals(diff);
        int denominatorFloor = easy ? 2 : hard ? 7 : 4;
        switch(kind) {
        case "add":case "sub":case "add_sub":
            boolean subtract = "sub".equals(kind);
            boolean mixed = "add_sub".equals(kind);
            int floor = arithmeticFloor(year, p, diff);
            if (mixed) {
                int mixedFloor = Math.max(2, floor);
                if (hard) mixedFloor = Math.max(mixedFloor, p.limit / 2);
                int subtotal = rand(mixedFloor, p.limit);
                a = rand(1, subtotal - 1);
                b = subtotal - a;
                c = rand(1, subtotal);
                return integer(a+" + "+b+" - "+c+" = ?", a+b-c, "从左到右，先加再减", false);
            }
            if (year == 7) {
                a = rand(-p.limit, p.limit);
                b = rand(-p.limit, p.limit);
            } else {
                int minOperand = Math.min(1, floor);
                int total = rand(floor, p.limit);
                a = subtract ? total : rand(minOperand, total - minOperand);
                b = subtract ? rand(minOperand, total) : total - a;
            }
            return subtract ? subtraction(a, b, year == 7) : addition(a, b, year == 7);
        case "mul":
            if (year == 2 && !easy) {
                boolean higherFirst = hard || RNG.nextBoolean();
                a = rand(higherFirst ? 6 : 1, p.factorA);
                b = rand(hard || !higherFirst ? 6 : 1, p.factorB);
            } else if (year == 7) {
                a = easy ? rand(-5, 5) : hard ? rand(6, 12) : rand(-12, 12);
                b = easy ? rand(-5, 5) : hard ? rand(-12, -6) : rand(-12, 12);
            } else {
                a = rand(1, p.factorA);
                b = rand(1, p.factorB);
            }
            return integer(operand(a)+" × "+operand(b)+" = ?",a*b,"把乘数拆开相乘，再合并结果",year>=7);
        case "div":
            if (year == 2 && !easy) {
                boolean higherDivisor = hard || RNG.nextBoolean();
                b = rand(higherDivisor ? 6 : 1, p.divisor);
                x = rand(hard || !higherDivisor ? 6 : 1, p.quotient);
            } else if (year == 7) {
                b = hard ? rand(-9, -5) : signed(rand(1, easy ? 5 : p.divisor));
                x = hard ? rand(-12, -6) : rand(1, easy ? 6 : p.quotient);
            } else {
                b = rand(1, p.divisor);
                x = rand(1, p.quotient);
            }
            return integer(operand(b*x)+" ÷ "+operand(b)+" = ?",x,"用商乘除数来检查",year>=7);
        case "add_mul":
            a=rand(1,99);b=rand(1,100-a);c=rand(1,9);return integer("("+a+" + "+b+") × "+c+" = ?",(a+b)*c,"先算括号，再计算乘法",false);
        case "decimal_add":case "decimal_sub":case "decimal_mul":case "decimal_div":
            a=rand(0,p.decimalMax);
            if("decimal_add".equals(kind)) b=rand(0,p.decimalMax-a);
            else if("decimal_sub".equals(kind)) b=rand(0,a);
            else if("decimal_div".equals(kind)) {b=rand(1,9);a=b*rand(1,Math.max(1,p.decimalMax/b));}
            else {a=rand(1,p.decimalMax);b=rand(1,p.decimalMax);}
            return decimal(a,b,kind);
        case "fraction_add":case "fraction_sub":
            c=rand(denominatorFloor,p.denominator);a=rand(0,c);b=rand(0,c);if("fraction_sub".equals(kind)&&a<b){int t=a;a=b;b=t;}
            return fraction(a+"/"+c+("fraction_sub".equals(kind)?" - ":" + ")+b+"/"+c+" = ?","fraction_sub".equals(kind)?a-b:a+b,c);
        case "fraction_mul":case "fraction_div":
            b=rand(denominatorFloor,p.denominator);x=rand(denominatorFloor,p.denominator);a=rand(0,b);c=rand(1,x);
            return fraction(a+"/"+b+("fraction_div".equals(kind)?" ÷ ":" × ")+c+"/"+x+" = ?","fraction_div".equals(kind)?a*x:a*c,"fraction_div".equals(kind)?b*c:b*x);
        case "percent_of":
            a = easy ? rand(1, 10) * 10 : hard ? rand(21, 100) * 5 : rand(1, 100) * 5;
            int[] percents = easy ? new int[]{10, 20, 25, 50, 100}
                    : hard ? new int[]{5, 15, 35, 65, 75} : new int[]{5, 10, 20, 25, 50, 75, 100};
            b = percents[RNG.nextInt(percents.length)];
            return fixedQuestion(a+" 的 "+b+"% 是多少？",a*b,100,100,"百分数先写成分母是 100 的分数");
        case "ratio_missing":
            a = rand(hard ? 6 : 1, easy ? 5 : 12);
            b = rand(hard ? 6 : 1, easy ? 5 : 12);
            c = rand(hard ? 5 : 2, easy ? 5 : 10);
            return integer(a+" : "+b+" = x : "+(b*c)+"，x = ?",a*c,"比的前后项同时乘相同的数",false);
        case "equation":
            a = rand(hard ? 5 : 1, easy ? 4 : 8);
            b = rand(easy ? -10 : -20, easy ? 10 : hard ? -8 : 20);
            x = rand(easy ? -6 : -12, easy ? 6 : hard ? -6 : 12);
            return integer("解方程: "+a+"x "+(b<0?"-":"+")+" "+Math.abs(b)+" = "+(a*x+b),x,"等式两边做相同运算，逐步求出未知数",true);
        case "linear_eval":
            a = rand(hard ? 6 : 1, easy ? 5 : 12);
            b = rand(easy ? 0 : -20, easy ? 10 : hard ? -6 : 20);
            x = rand(easy ? 0 : -9, easy ? 6 : hard ? -4 : 9);
            return integer("当 x="+x+"，"+a+"x"+term(b)+" = ?",a*x+b,"把 x 的值代入，先乘后加减",true);
        case "power_product":
            a = rand(hard ? 5 : 1, easy ? 4 : 8);
            b = rand(hard ? 5 : 1, easy ? 4 : 8);
            return integer("x^"+a+" × x^"+b+" = x^?",a+b,"同底数幂相乘，底数不变，指数相加",true);
        default:
            int rootFloor = easy || hard ? 1 : 4;
            a = rand(rootFloor, p.rootMax);
            b = rand(rootFloor, p.rootMax);
            if (hard) a = -a;
            else if (a == b) b = a == p.rootMax ? rootFloor : a + 1;
            return quadratic(a, b);
        }
    }
    private static int arithmeticFloor(int year, Policy p, String difficulty) {
        if (MathPractice.EASY.equals(difficulty)) return 0;
        boolean hard = MathPractice.HARD.equals(difficulty);
        if (year == 0) return hard ? 9 : 6;
        if (year == 1) return hard ? p.limit * 3 / 4 : p.limit == 20 ? 11 : 21;
        if (year == 2) return hard ? 50 : 21;
        return 0;
    }
    private static JSONObject addition(int a, int b, boolean signed) {
        return integer(operand(a)+" + "+operand(b)+" = ?", a+b, "把相同数位对齐后相加", signed);
    }
    private static JSONObject subtraction(int a, int b, boolean signed) {
        return integer(operand(a)+" - "+operand(b)+" = ?", a-b, "看清减数，按数位计算", signed);
    }
    private static JSONObject decimal(int a,int b,String kind) {
        int n=a+b,scale=10;String symbol="+",right=fixed(b,10);
        if("decimal_sub".equals(kind)){n=a-b;symbol="-";}
        else if("decimal_mul".equals(kind)){n=a*b;scale=100;symbol="×";}
        else if("decimal_div".equals(kind)){n=a/b;symbol="÷";right=String.valueOf(b);}
        return fixedQuestion(fixed(a,10)+" "+symbol+" "+right+" = ?",n,scale,1,"按小数位数计算，最后检查小数点");
    }
    private static JSONObject fixedQuestion(String expression,int n,int scale,int step,String hint) {
        List<String> options=new ArrayList<>();options.add(fixed(n,scale));
        for(int delta:new int[]{1,-1,2,-2,3,-3,4,5}) {if(n+delta*step<0)continue;addOption(options,fixed(n+delta*step,scale));if(options.size()==3)break;}
        return question(expression,fixed(n,scale),options,hint);
    }
    private static JSONObject fraction(String expression,int n,int d) {
        List<String> options=new ArrayList<>();String answer=rat(n,d);options.add(answer);
        for(int delta:new int[]{1,-1,2,-2,3,-3,4,5}) {if(n+delta<0)continue;addOption(options,rat(n+delta,d));if(options.size()==3)break;}
        return question(expression,answer,options,"按分数运算法则计算，结果约成最简分数");
    }
    private static JSONObject quadratic(int a,int b) {
        if(a>b){int t=a;a=b;b=t;}String answer=roots(a,b);List<String> options=new ArrayList<>();options.add(answer);options.add(roots(a+1,b+1));options.add(roots(a-1,b-1));
        return question("x²"+term(-a-b)+"x"+term(a*b)+"=0，x=?",answer,options,"找两个数，使它们的和与积符合系数，再因式分解");
    }
    private static JSONObject integer(String expression,int n,String hint,boolean signed) {
        List<String> options=new ArrayList<>();options.add(String.valueOf(n));
        for(int delta:new int[]{1,-1,2,-2,3,-3,4,5}) {if(!signed&&n+delta<0)continue;addOption(options,String.valueOf(n+delta));if(options.size()==3)break;}
        return question(expression,String.valueOf(n),options,hint);
    }
    private static void addOption(List<String> options,String option) {if(!options.contains(option))options.add(option);}
    private static JSONObject question(String expression,String answer,List<String> options,String hint) {
        Collections.shuffle(options,RNG);JSONObject q=new JSONObject();
        try {q.put("expression",expression);q.put("answer",answer);q.put("options",new JSONArray(options));q.put("hint",hint);} catch(Exception e){throw new IllegalStateException("Cannot construct math question",e);}
        return q;
    }
    private static int rand(int low,int high) {return low+RNG.nextInt(high-low+1);}
    private static int signed(int n) {return RNG.nextBoolean() ? -n : n;}
    private static String operand(int n) {return n<0?"("+n+")":String.valueOf(n);}
    private static String term(int n) {return n<0?String.valueOf(n):"+"+n;}
    private static String roots(int a,int b) {return Math.min(a,b)+" 或 "+Math.max(a,b);}
    private static String fixed(int n,int scale) {
        String value=String.format(Locale.US,scale==100?"%d.%02d":"%d.%01d",n/scale,n%scale);
        while(value.endsWith("0"))value=value.substring(0,value.length()-1);
        return value.endsWith(".")?value.substring(0,value.length()-1):value;
    }
    private static String rat(int n,int d) {int a=n,b=d;while(b!=0){int t=a%b;a=b;b=t;}n/=a;d/=a;return d==1?String.valueOf(n):n+"/"+d;}
}
