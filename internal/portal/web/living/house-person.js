// Presentation only. Position, presence, admission and tasks stay with the existing HOUSE scene.
(function(global) {
  "use strict";
  const ids = new Set(["mio","lumina","midori","shiro","kuro"]);
  const cache = new Map(), modes = ["normal","typing","mouse","writing","support","handle"];
  const emotions = ["neutral","joy","smile","sad","angry","surprised","confused","shy","focused","sleepy"];
  const bones = ["root","hips","spine","head",...["L","R"].flatMap(s=>["shoulder","elbow","wrist","thigh","shin","foot"].map(x=>x+s))];
  const farGeometries=new WeakMap();
  function installFarMeshes(parser,THREE,gltf) {
    const todo=[];gltf.scene.traverse(mesh=>{
      if(!mesh.isSkinnedMesh)return;
      const relation=parser.associations.get(mesh), primitive=parser.json.meshes[relation?.meshes]?.primitives[relation?.primitives??0];
      const ai=primitive?.extras?.houseFarIndex;if(!Number.isInteger(ai))return;
      todo.push(parser.getDependency("accessor",ai).then(index=>{
        const hi=mesh.geometry;if(farGeometries.has(hi))return;
        const lo=new THREE.BufferGeometry();
        for(const key of Object.keys(hi.attributes))lo.setAttribute(key,hi.attributes[key]);
        lo.morphAttributes=hi.morphAttributes;lo.morphTargetsRelative=hi.morphTargetsRelative;
        lo.setIndex(index);lo.boundingBox=hi.boundingBox;lo.boundingSphere=hi.boundingSphere;
        farGeometries.set(hi,lo);
      }));
    });return Promise.all(todo);
  }
  function hands(action) {
    if (action==="type" || action==="typing") return ["typing","typing"];
    if (["mouse","review","mouse_use"].includes(action)) return ["normal","mouse"];
    if (["notes","draw","writing"].includes(action)) return ["normal","writing"];
    if(["read","magazine","reclineBook","reclineMagazine"].includes(action))return ["support","support"];
    if(["tea","sofaTea"].includes(action))return ["normal","handle"];
    return ["normal","normal"];
  }
  function expression(value,action) {
    const e=Number.isInteger(value) ? value : emotions.indexOf(value);
    if(e>=0 && e<10)return e;
    return action==="sleep"?9:["type","review","notes","draw"].includes(action)?8:action==="talk"?2:0;
  }
  function cloneRig(THREE, prototype) {
    const model=prototype.clone(true), src=[], dst=[], links=new Map(), skeletons=new Map(), mats=new Map();
    prototype.traverse(o=>src.push(o));model.traverse(o=>dst.push(o));
    src.forEach((o,i)=>links.set(o,dst[i]));
    const joints={},parts={},disposables=[], faceMaps=[], cloth=[], softSupport=[], lodParts=[];
    src.forEach((o,i)=>{
      const obj=dst[i];
      if(obj.isBone)joints[obj.name]=obj;
      if(!o.isSkinnedMesh)return;
      if(!skeletons.has(o.skeleton)) {
        const skeleton=new THREE.Skeleton(o.skeleton.bones.map(b=>links.get(b)),o.skeleton.boneInverses);
        skeletons.set(o.skeleton,skeleton);disposables.push(skeleton);
      }
      obj.bind(skeletons.get(o.skeleton),o.bindMatrix);
      const far=farGeometries.get(o.geometry);if(far)lodParts.push([obj,o.geometry,far]);
      if(obj.morphTargetDictionary?.Seat_narrow===0 && obj.morphTargetDictionary?.Seat_wide===1)cloth.push(obj);
      if (!mats.has(o.material)) {
        // Preserve the illustrations' colour; they already carry hand-painted diffuse shading.
        const m=new THREE.MeshBasicMaterial({name:o.material.name,map:o.material.map,color:o.material.color,side:o.material.side,
          alphaTest:o.material.alphaTest,depthWrite:true,toneMapped:false});
        if(m.name==="Face_Expressions" && m.map) {
          m.map=m.map.clone();m.map.needsUpdate=true;faceMaps.push(m.map);disposables.push(m.map);
          m.polygonOffset=true;m.polygonOffsetFactor=-1;m.polygonOffsetUnits=-1;
        }
        mats.set(o.material,m);disposables.push(m);
      }
      obj.material=mats.get(o.material);obj.frustumCulled=false;
      if(cloth.includes(obj)||["Twin_curls","Side_waves","Back_hair"].includes(obj.name)){
        // Cushion contact is a deformation, not a cut-out. Only the soft garment/hair
        // material is projected onto the usable upholstered surface. Free edges still drape.
        const m=obj.material.clone(),box={value:new THREE.Vector4()},contact={value:new THREE.Vector2()};
        const padding=obj.name==="Open_front_overskirt"?.006:.003;
        m.customProgramCacheKey=()=>"HOUSE-support-v2";
        m.onBeforeCompile=shader=>{
          shader.uniforms.houseBounds=box;shader.uniforms.houseSupport=contact;
          shader.vertexShader="uniform vec4 houseBounds;uniform vec2 houseSupport;\n"+shader.vertexShader.replace("#include <skinning_vertex>", `#include <skinning_vertex>
          if(houseSupport.y>0.0){
            vec3 w=(modelMatrix*vec4(transformed,1.0)).xyz;
            float inset=min(min(w.x-houseBounds.x,houseBounds.y-w.x),min(w.z-houseBounds.z,houseBounds.w-w.z));
            float rise=max(0.0,houseSupport.x-w.y)*smoothstep(-.04,.015,inset)*houseSupport.y;
            vec3 vy=vec3(modelMatrix[0].y,modelMatrix[1].y,modelMatrix[2].y);
            transformed+=vy*(rise/max(dot(vy,vy),.000001));
          }`);
        };
        obj.userData.houseSupport={box,contact,padding};softSupport.push(obj);obj.material=m;disposables.push(m);
      }
      if(/^hand_[LR]_/.test(obj.name)){parts[obj.name]=obj;obj.visible=obj.name.endsWith("_normal");}
      obj.castShadow=false;obj.receiveShadow=false;
    });
    if(bones.some(k=>!joints[k]) || faceMaps.length!==1 || ["L","R"].some(s=>modes.some(m=>!parts["hand_"+s+"_"+m]))) {
      disposables.forEach(x=>x.dispose?.());throw new Error("HOUSE avatar rig contract mismatch");
    }
    return {model,joints,parts,lodParts,isFar:false,cloth,softSupport,materials:[...mats.values(),...softSupport.map(x=>x.material)],disposables,faceMap:faceMaps[0],opacity:1,face:-1,handKey:""};
  }
  function ensure(actor,THREE,Loader,url) {
    if(!ids.has(actor.id)||actor.personState||actor.personDisposed)return;
    actor.personState="loading";
    if(!cache.has(url))cache.set(url,new Promise((ok,no)=>{
      const loader=new Loader();
      // The original GLBs carry both images. Decode their bytes directly: no external
      // images and no blob: network request (PORTAL deliberately has connect-src 'self').
      loader.register(parser=>({name:"HOUSE_distant_geometry",afterRoot:gltf=>installFarMeshes(parser,THREE,gltf)}));
      loader.register(parser=>({name:"HOUSE_embedded_image",loadTexture(i){
        const def=parser.json.textures[i],img=parser.json.images[def.source];
        if(!Number.isInteger(img.bufferView) || !["image/jpeg","image/png"].includes(img.mimeType))return null;
        return parser.getDependency("bufferView",img.bufferView)
          .then(buf=>global.createImageBitmap(new Blob([buf],{type:img.mimeType}),{colorSpaceConversion:"none",premultiplyAlpha:"none"}))
          .then(bitmap=>{const tex=new THREE.Texture(bitmap);tex.flipY=false;
            tex.wrapS=tex.wrapT=THREE.ClampToEdgeWrapping;tex.needsUpdate=true;return tex;});
      }})); loader.load(url,g=>ok(g.scene),undefined,no);
    }));
    cache.get(url).then(src=>{
      if(actor.personDisposed)return;
      const rig=cloneRig(THREE,src);
      actor.person=rig;actor.personState="ready";rig.model.name="house-person-"+actor.id;
      rig.model.visible=false;actor.group.add(rig.model);
    }).catch(()=>{if(!actor.personDisposed)actor.personState="fallback";});
  }
  function dispose(actor) {
    actor.personDisposed=true;
    if(!actor.person)return;
    actor.person.disposables.forEach(o=>o.dispose?.());actor.person.model.removeFromParent();actor.person=null;
  }
  function fallback(actor) {
    if(!actor.person)return;
    actor.person.model.visible=false;actor.mesh?.layers.enable(0);
  }
  function pose(actor,state) {
    const rig=actor.person;if(!rig||!actor.mesh)return false;
    if(state.legacy){fallback(actor);return false;}
    const distant=Number.isFinite(state.pixelHeight) && state.pixelHeight<(rig.isFar?66:54);
    if(distant!==rig.isFar){for(const [m,hi,lo] of rig.lodParts)m.geometry=distant?lo:hi;rig.isFar=distant;}
    const {joints:b,model}=rig,h=actor.height,scale=h/.981;
    const a=state.action||"normal",distance=Number.isFinite(state.distance)?state.distance:null;
    const sit=Math.max(0,Math.min(1,state.mix||0)), tm=state.time||0, ang=distance===null?0:distance/(.47*h)*Math.PI*2;
    const recline=Math.max(0,Math.min(1,state.recline||0)), read=["read","magazine","reclineBook","reclineMagazine"].includes(a)||Boolean(state.preRead),sip=state.sip||0,tea=state.grip||0;
    const wave=distance===null?0:Math.sin(ang), swing=wave*(1-sit), working=sit && ["type","notes","draw","review","mouse"].includes(a);
    const backed=state.seatKind==="sofa" && state.backed!==false, sofa=backed?sit:0;
    const transfer=sit*(1-sit)*4, deep=sofa*Math.min(.046*scale,Math.max(0,(state.seatDepth||.2*scale)*.16));
    model.visible=true;actor.mesh.layers.disable(0);model.scale.setScalar(scale);model.rotation.y=Number.isFinite(state.heading)?state.heading:0;
    model.position.set(-Math.sin(model.rotation.y)*deep,sit&&Number.isFinite(state.seatY)?sit*(state.seatY-actor.group.position.y-.312*scale):0,-Math.cos(model.rotation.y)*deep);
    // Rotate around the pelvis, not the soles. Horizontal head travel follows the claimed pad.
    const side=state.restSide||1, roll=side*1.40*recline;
    let yaw=model.rotation.y,dy=(state.axisYaw||0)-yaw;model.rotation.y+=Math.atan2(Math.sin(dy),Math.cos(dy))*recline;
    model.rotation.z=roll;
    model.position.x+=Math.cos(model.rotation.y)*side*scale*.345*Math.sin(1.40*recline);
    model.position.z-=Math.sin(model.rotation.y)*side*scale*.345*Math.sin(1.40*recline);
    model.position.y+=scale*(.345*(1-Math.cos(roll))+.13*recline);
    b.hips.rotation.set(.03*sit,.024*swing,.025*swing);b.spine.rotation.set((working?.09:.008*Math.sin(tm*2))-.14*sofa+.22*transfer,-.026*swing+(state.look||0)*sofa*.15,-.016*swing);
    b.head.rotation.set(read?.22*sit:working?.10:.008*Math.sin(tm*1.6),(state.look||0)*sofa*.4+.014*Math.sin(tm*1.4),.012*swing);
    for (const [s,k] of [["L",1],["R",-1]]) {
      const step=Math.max(0,-k*swing), half=k*swing;
      b["thigh"+s].rotation.set(-.48*half*(1-sit)-1.40*sit*(1-recline)-.18*recline,0,k*.025*sit);
      b["shin"+s].rotation.set(.54*step*(1-sit)+1.43*sit*(1-recline)-.30*sofa*(1-recline)+(.16+.11*k)*recline,0,0);
      b["foot"+s].rotation.set(.23*half*(1-sit)-.025*sit,0,0);
      const pulse=working?.08*Math.sin(tm*(a==="type"?11:4)+k*1.5):0;
      b["shoulder"+s].rotation.set(.22*half-(read?.75:working?.73:s==="R"&&tea?.65+.55*sip:.08)*sit,0,-k*(1.31-(working?.35:.07)*sit),"XYZ");
      b["elbow"+s].rotation.set(0,-k*(.12+sit*(read?1.05:working?.87:s==="R"&&tea?.9+.4*sip:.35)+pulse),k*.03);
      b["wrist"+s].rotation.set(.02+Math.abs(pulse)*.4,k*.04,0);
    }
    const span=Math.max(0,Math.min(1,((state.seatDepth||.22*scale)/scale-.143)/.149));
    for(const mesh of rig.cloth){mesh.morphTargetInfluences[0]=sit*(1-span)*(1-recline);mesh.morphTargetInfluences[1]=sit*span*(1-recline);}
    for(const obj of rig.softSupport){
      const {box,contact,padding}=obj.userData.houseSupport,seat=state.support;
      if(seat && Number.isFinite(seat.minX) && sit>0){
        box.value.set(seat.minX,seat.maxX,seat.minZ,seat.maxZ);
        // Arm the contact plane before the garment reaches the cushion. Vertices above it stay untouched.
        const t=Math.max(0,Math.min(1,sit/.045));contact.value.set(state.seatY+padding,t*t*(3-2*t));
      }else contact.value.y=0;
    }
    const duo=hands(a==="sofaTea"?(state.preRead?"read":state.grip>.02?"tea":"normal"):a), key=duo.join(":");if(key!==rig.handKey){
      for (const [i,s] of ["L","R"].entries())for(const m of modes)rig.parts["hand_"+s+"_"+m].visible=m===duo[i];rig.handKey=key;
    }
    const face=expression(state.emotion,a);if(face!==rig.face){rig.faceMap.offset.set((face%5)/5,Math.floor(face/5)/2);rig.face=face;}
    const opacity=Number.isFinite(state.opacity)?state.opacity:1;
    if(Math.abs(opacity-rig.opacity)>.001){for(const mat of rig.materials) {
      const tr=opacity<.999;if(mat.transparent!==tr){mat.transparent=tr;mat.depthWrite=!tr;mat.needsUpdate=true;}
      mat.opacity=opacity;
    }rig.opacity=opacity;}
    return true;
  }
  // Reach via the existing shoulder and elbow only. The arm never stretches.
  function reach(actor,s,world,THREE,blend=1){
    const rig=actor.person;if(!rig||blend<=0)return;
    const a=rig.joints["shoulder"+s],e=rig.joints["elbow"+s],w=rig.joints["wrist"+s],k=s==="L"?1:-1;
    const target=a.parent.worldToLocal(world.clone()).sub(a.position),len=target.length();if(len<1e-5)return;
    const axis=target.multiplyScalar(1/len),u=e.position.length(),v=w.position.length(),d=Math.min(u+v-.0001,Math.max(Math.abs(u-v)+.0001,len));
    const h=(u*u+d*d-v*v)/(2*d),pole=new THREE.Vector3(k,-.8,-.12);pole.addScaledVector(axis,-pole.dot(axis)).normalize();
    const rel=axis.clone().multiplyScalar(h).addScaledVector(pole,Math.sqrt(Math.max(0,u*u-h*h)));
    const q=new THREE.Quaternion().setFromUnitVectors(e.position.clone().normalize(),rel.clone().normalize());
    a.quaternion.slerp(q,blend);
    const lower=axis.clone().multiplyScalar(d).sub(rel).applyQuaternion(q.clone().invert()).normalize();
    e.quaternion.slerp(new THREE.Quaternion().setFromUnitVectors(w.position.clone().normalize(),lower),blend);
    w.updateWorldMatrix(true,false);
  }
  // Never force a new actor into a snapshot or report a task/emotion as an authoritative fact.
  const api=Object.freeze({ids:[...ids],hands,expression,ensure,fallback,pose,reach,dispose});
  global.houseSDPerson=api;if(typeof module!=="undefined" && module.exports)module.exports=api;
})(typeof window!=="undefined"?window:globalThis);
