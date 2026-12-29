const test = require("node:test"), assert=require("node:assert/strict");
const a=require("../web/living/house-person.js");
test("existing identities, task-specific wrists and unknown fallback",()=>{
 assert.deepEqual([...a.ids].sort(),["kuro","lumina","midori","mio","shiro"]);
 for(const [act,l,r] of [["type","typing","typing"],["mouse","normal","mouse"],["review","normal","mouse"],["notes","normal","writing"],["read","support","support"],["reclineMagazine","support","support"],["tea","normal","handle"],["unknown","normal","normal"]])assert.deepEqual(a.hands(act),[l,r]);
});
test("manifest order and fallback without creating an authoritative feeling",()=>{
 "neutral joy smile sad angry surprised confused shy focused sleepy".split(" ").forEach((v,i)=>assert.equal(a.expression(v,"type"),i));
 assert.equal(a.expression(undefined,"notes"),8);assert.equal(a.expression(300,"unknown"),0);
});
