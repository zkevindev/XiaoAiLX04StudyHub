#!/usr/bin/env python3
"""Run the shipping partner-selection store with JVM SharedPreferences fakes.

No backend writes or device needed. The enhanced fake also models Android's
commit failure after an in-process preferences update.
"""
import importlib.util
from pathlib import Path
import shutil
import subprocess

ROOT = Path(__file__).resolve().parent.parent
BUILD = ROOT / 'android/build/pet-selection-checks'
SRC = BUILD / 'src'

CHECKS = r'''
package com.lx04.study;
import android.content.*;
import java.util.*;

public class PetSelectionChecks {
 static int checks;
 static void check(boolean value,String message){checks++;if(!value)throw new AssertionError(message);}
 static Context.Memory memory(Context c){return (Context.Memory)c.getSharedPreferences("lx04_pet_selection_v1",0);}
 static void normalization(){
  for(String v:new String[]{null,"","CAT","rabbit","horse"," dog "})check(PetSelectionStore.normalize(v).equals("cat"),"Unknown partner normalizes to cat");
  for(String v:new String[]{"cat","dog","bunny"})check(PetSelectionStore.normalize(v).equals(v),"Known partner is retained");
 }
 static void initialAndParent(){
  Context c=new Context();PetSelectionStore s=new PetSelectionStore(c,"initial");
  check(s.kind("dog").equals("dog")&&!s.pending(),"First use honors normalized caller fallback without a local pending change");
  check(s.kind("bad").equals("cat"),"Invalid fallback normalizes");
  check(s.reconcile("bunny").equals("bunny")&&!s.pending(),"Initial bootstrap is accepted");
  check(new PetSelectionStore(new Context(),"initial").kind("cat").equals("bunny"),"Server choice survives store/context recreation");
  check(s.reconcile("dog").equals("dog")&&!s.pending(),"Parent change is accepted when no local selection awaits confirmation");
  check(s.reconcile("").equals("dog")&&s.reconcile(null).equals("dog")&&s.reconcile("  ").equals("dog"),"An empty bootstrap cannot erase the selected partner");
  check(s.reconcile("bad").equals("cat"),"Unknown server partner follows normalization contract");
 }
 static void pendingAndOffline(){
  Context c=new Context();PetSelectionStore s=new PetSelectionStore(c,"offline");s.reconcile("cat");
  check(s.choose("dog")&&s.kind("cat").equals("dog")&&s.pending(),"User choice is committed before presenting local success");
  check(s.reconcile("cat").equals("dog")&&s.pending(),"An old bootstrap cannot roll back a pending local choice");
  check(s.reconcile("").equals("dog")&&s.pending(),"Missing server state cannot falsely acknowledge local choice");
  PetSelectionStore restored=new PetSelectionStore(new Context(),"offline");
  check(restored.kind("cat").equals("dog")&&restored.pending(),"Offline choice and synchronization intent survive recreation");
  check(restored.reconcile("dog").equals("dog")&&!restored.pending(),"Matching backend state acknowledges the desired partner");
  check(s.kind("cat").equals("dog")&&!s.pending(),"Multiple stores observe one committed connection state");
  check(restored.reconcile("bunny").equals("bunny")&&!restored.pending(),"Later parent changes are no longer blocked after acknowledgement");
  check(restored.choose("cat")&&restored.choose("dog")&&restored.choose("bunny"),"Rapid partner changes commit the latest desired value");
  for(String old:new String[]{"cat","dog","cat"})check(restored.reconcile(old).equals("bunny")&&restored.pending(),"Older different partner snapshots retain the latest choice");
  check(restored.reconcile("bunny").equals("bunny")&&!restored.pending(),"Latest chosen partner clears pending only on matching confirmation");
  check(restored.choose("invalid")&&restored.kind("dog").equals("cat")&&restored.pending(),"Invalid direct choice uses safe cat and retains synchronization intent");
  check(restored.reconcile(null).equals("cat")&&restored.pending(),"Empty server kind never acknowledges pending cat");
 }
 static void isolation(){
  Context c=new Context();PetSelectionStore a=new PetSelectionStore(c,"connection-A"),b=new PetSelectionStore(c,"connection-B");
  check(a.choose("bunny"),"Connection A chooses bunny");
  check(b.kind("dog").equals("dog")&&!b.pending(),"Another connection cannot inherit local choice or pending state");
  check(b.reconcile("dog").equals("dog"),"Connection B accepts its server state");
  check(a.kind("cat").equals("bunny")&&a.pending(),"Another connection's server update cannot replace this pending selection");
 }
 static void failure(){
  Context c=new Context();Context.Memory m=memory(c);PetSelectionStore s=new PetSelectionStore(c,"failure");s.reconcile("cat");
  m.failNextCommit=true;
  check(!s.choose("dog")&&s.kind("bunny").equals("cat")&&!s.pending(),"A failed durable choice cannot claim success or mutate visible state");
  m.applyBeforeFailure=true;m.failNextCommit=true;
  check(!s.choose("bunny")&&s.kind("dog").equals("cat")&&!s.pending(),"Android-style failed commit rolls back the in-process map");
  check(new PetSelectionStore(new Context(),"failure").kind("dog").equals("cat"),"A recreated store cannot observe a failed in-memory choice");
  check(s.choose("dog"),"Selection can retry after storage failure");
  m.failNextCommit=true;
  check(s.reconcile("dog").equals("dog")&&s.pending(),"Failed acknowledgement keeps pending for a later retry");
  check(s.reconcile("dog").equals("dog")&&!s.pending(),"A later acknowledgement commits successfully");
  m.failNextCommit=true;
  check(s.reconcile("bunny").equals("dog")&&s.kind("cat").equals("dog")&&!s.pending(),"Failed server update preserves the committed partner");
  m.failAllCommits=true;
  check(!s.choose("bunny")&&s.kind("cat").equals("dog")&&!s.pending(),"Persistent commit failure still restores visible in-process state");m.failAllCommits=false;
  PetSelectionStore absent=new PetSelectionStore(c,"failure-absent");m.failNextCommit=true;
  check(!absent.choose("dog")&&absent.kind("bunny").equals("bunny")&&!absent.pending(),"Failed first choice does not overwrite the fallback");
 }
 public static void main(String[] args){normalization();initialAndParent();pendingAndOffline();isolation();failure();System.out.println("PASS "+checks+" partner-selection checks (production store, JVM preferences)");}
}
'''


def main():
    spec = importlib.util.spec_from_file_location('learning_fakes', ROOT / 'scripts/verify_learning_flow.py')
    fakes = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(fakes)
    sources = {name: fakes.SOURCES[name] for name in ('android/content/Context.java', 'android/content/SharedPreferences.java')}
    # Android updates the in-process map before the asynchronous disk result is known.
    context = sources['android/content/Context.java']
    context = context.replace('public boolean failNextCommit;', 'public boolean failNextCommit,applyBeforeFailure,failAllCommits;')
    old = 'if(failNextCommit){failNextCommit=false;return false;}for(String k:remove)data.remove(k);data.putAll(put);return true;'
    new = 'boolean fail=failNextCommit||failAllCommits;failNextCommit=false;if(fail&&!applyBeforeFailure&&!failAllCommits)return false;for(String k:remove)data.remove(k);data.putAll(put);return !fail;'
    assert old in context
    sources['android/content/Context.java'] = context.replace(old, new)
    sources['com/lx04/study/PetSelectionChecks.java'] = CHECKS
    if BUILD.exists():
        shutil.rmtree(BUILD)
    for name, content in sources.items():
        target = SRC / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(content)
    classes = BUILD / 'classes'
    classes.mkdir()
    real = ROOT / 'android/app/src/main/java/com/lx04/study/PetSelectionStore.java'
    subprocess.run(['javac', '--release', '8', '-encoding', 'UTF-8', '-d', str(classes), *map(str, SRC.rglob('*.java')), str(real)], check=True)
    subprocess.run(['java', '-cp', str(classes), 'com.lx04.study.PetSelectionChecks'], check=True)


if __name__ == '__main__':
    main()
