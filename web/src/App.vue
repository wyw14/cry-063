<script setup lang="ts">
import { ref, computed } from 'vue'
type Pack = { id:string; title:string; version:string; status:string; size:number }
const packs = ref<Pack[]>([{id:'pack-demo',title:'现场安全入门',version:'2026.1',status:'已发布',size:1024}])
const query = ref('')
const visible = computed(() => packs.value.filter(p => p.title.includes(query.value)))
function claim(pack: Pack) { window.alert(`已创建 ${pack.title} 的离线领取任务`) }
</script>
<template>
  <main class="shell"><header><h1>培训资料离线包中心</h1><p>断网也能管理批准的课程资料与空间配额</p></header>
    <nav><button>资料包库</button><button>制作向导</button><button>空间治理</button><button>失败中心</button><button>审计</button></nav>
    <section><input v-model="query" placeholder="搜索课程或资料包"/><article v-for="pack in visible" :key="pack.id" class="card"><div><h2>{{ pack.title }}</h2><span>{{ pack.version }} · {{ pack.status }} · {{ pack.size }} KB</span></div><button @click="claim(pack)">领取</button></article></section>
  </main>
</template>
<style scoped>
.shell{max-width:920px;margin:40px auto;font:16px/1.6 system-ui;color:#243447}.shell header{background:#0f766e;color:white;padding:28px;border-radius:12px}.shell nav{display:flex;gap:8px;margin:18px 0}.shell button{border:0;border-radius:8px;padding:10px 14px;background:#e2e8f0;cursor:pointer}.shell section{background:#f8fafc;padding:20px;border-radius:12px}.shell input{width:100%;padding:12px;margin-bottom:12px;border:1px solid #cbd5e1;border-radius:8px}.card{display:flex;justify-content:space-between;align-items:center;background:white;padding:16px;margin:10px 0;border-radius:10px;box-shadow:0 1px 3px #cbd5e1}.card button{background:#0f766e;color:white}.card h2{margin:0 0 4px}.card span{color:#64748b;font-size:13px}
</style>
