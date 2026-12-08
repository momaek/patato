// 前端约定的机械检查，取代 docs/ui/README.md「设计约定」里能自动判断的部分：
//   1. 组件只用语义颜色 token，不写原始色值（品牌渐变等例外写进 allowRawColor）
//   2. 用户侧文案都在 portal/src/locales，模板里不写中文
//   3. 纯图标按钮必须有 aria-label
//   4. 不从外网加载字体
// 用法：node scripts/lint-conventions.mjs（在 web/ 下），有违规时退出码 1。
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'

const root = new URL('..', import.meta.url).pathname

// 有意写死的颜色：品牌标志、登录页装饰光斑、二维码、浏览器 theme-color。
const allowRawColor = new Set([
  'portal/src/components/Brand.vue',
  'portal/src/components/AuthShell.vue',
  'portal/src/components/SubscriptionLink.vue',
  'portal/src/main.ts',
])
// 用户侧模板里允许出现的中文：与服务端返回值比较，不是界面文案。
const allowPortalHan = [/=== '正常'/]

function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist') continue
    const p = join(dir, name)
    if (statSync(p).isDirectory()) walk(p, out)
    else if (/\.(vue|ts)$/.test(name) && !name.endsWith('.d.ts')) out.push(p)
  }
  return out
}

const errors = []
const report = (file, line, msg) => errors.push(`${file}:${line}: ${msg}`)

const rawColor = /#[0-9a-fA-F]{3}(?:[0-9a-fA-F]{3})?(?:[0-9a-fA-F]{2})?\b|\brgba?\(/
const comment = /^\s*(\/\/|\*|\/\*|<!--)/

for (const abs of walk(join(root, 'admin/src')).concat(walk(join(root, 'portal/src')), walk(join(root, 'packages/ui/src')))) {
  const file = relative(root, abs)
  const lines = readFileSync(abs, 'utf8').split('\n')
  lines.forEach((text, i) => {
    const n = i + 1
    if (comment.test(text)) return
    // 1. 原始色值（href="#..." 锚点除外）
    const stripped = text.replace(/href="#[^"]*"/g, '')
    if (!allowRawColor.has(file) && rawColor.test(stripped)) {
      report(file, n, '原始色值：改用语义 token（bg-card、text-ink、bg-accent…），颜色定义在 packages/ui/src/styles.css')
    }
    // 2. 用户侧中文文案
    if (file.startsWith('portal/src/') && !file.startsWith('portal/src/locales/') && /\p{Script=Han}/u.test(text)) {
      if (!allowPortalHan.some((re) => re.test(text))) {
        report(file, n, '用户侧文案写进 portal/src/locales，用 t() 引用')
      }
    }
    // 4. 外网字体
    if (/fonts\.(googleapis|gstatic)\.com/.test(text)) {
      report(file, n, '不从外网加载字体：用 @fontsource 打包，中文回落到系统字体')
    }
  })
  // 3. 纯图标按钮：size="icon" 的按钮或只包一个图标的 <button>
  if (file.endsWith('.vue')) {
    const src = lines.join('\n')
    const btn = /<(Button|button)\b([^>]*)>\s*(<[A-Z][A-Za-z0-9]*\b[^>]*\/>)\s*<\/\1>/g
    for (const m of src.matchAll(btn)) {
      if (!/aria-label/.test(m[2])) {
        report(file, src.slice(0, m.index).split('\n').length, '纯图标按钮缺少 aria-label')
      }
    }
    for (const m of src.matchAll(/<(Button|button)\b([^>]*size="icon"[^>]*)>/g)) {
      if (!/aria-label/.test(m[2])) {
        report(file, src.slice(0, m.index).split('\n').length, 'size="icon" 的按钮缺少 aria-label')
      }
    }
  }
}

if (errors.length) {
  console.error(errors.join('\n'))
  console.error(`\n${errors.length} 处违反前端约定`)
  process.exit(1)
}
console.log('frontend conventions ok')
