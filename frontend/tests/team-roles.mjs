import assert from 'node:assert/strict'
import {readFileSync,existsSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/team-roles.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {teamRoles,roleRank,assignableRoles,canManageRole,canManageMember}=exports
const goPath=new URL('../../backend/internal/domain/audit_actor.go',import.meta.url)
const go=existsSync(goPath)?readFileSync(goPath,'utf8'):null
for (const [role,rank] of teamRoles.map(r=>[r,({owner:5,admin:4,manager:3,sales:2,member:2,viewer:1})[r]])) {
  if(go)assert.match(go,new RegExp('case Role'+role[0].toUpperCase()+role.slice(1)+':\\s*return '+rank))
  assert.equal(roleRank(role),rank)
  for (const target of [...teamRoles,'invalid']) {
    assert.equal(canManageRole(role,target),roleRank(target)>0&&target!=='owner'&&rank>roleRank(target))
    assert.equal(canManageMember(role,'same',{role:target,user:{id:'same'}}),false)
    assert.equal(canManageMember(role,'actor',{role:target,user:{id:'target'}}),canManageRole(role,target))
  }
}
assert.deepEqual(assignableRoles('admin'),['manager','sales','member','viewer'])
assert.deepEqual(assignableRoles('owner'),['admin','manager','sales','member','viewer'])
assert.deepEqual(assignableRoles(undefined),[])
assert.equal(roleRank('__proto__'),0)
assert.equal(canManageMember('owner',undefined,{role:'member',user:{id:'member'}}),false)
console.log('PASS team role hierarchy and self-edit guards match backend')
