<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref } from "vue";
import { GetLatestRelease, GetVersion, UpdateTo, CancelUpdate } from "../../wailsjs/go/handler/App";
import { EventsOn, EventsOff } from "../../wailsjs/runtime/runtime";
import { ElMessageBox } from "element-plus";
import { NotifyError, NotifySuccess } from "../utils/notify.ts";
import { useI18n } from "vue-i18n";
import { marked } from "marked";
import { BrowserOpenURL } from "../../wailsjs/runtime/runtime";
import { Loading } from '@element-plus/icons-vue'

const { t } = useI18n()
const version = ref('dev')
const checking = ref(false)

// 下载状态
const downloading = ref(false)
const downloadPercent = ref(0)
const downloadedBytes = ref(0)
const totalBytes = ref(0)
const installing = ref(false)

const formatBytes = (bytes: number): string => {
  if (bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(1024))
  return (bytes / Math.pow(1024, i)).toFixed(1) + ' ' + units[i]
}

// 从版本字符串中解析出语义化版本 (major, minor, patch)，无法解析时返回 null
// 兼容 "v0.12.0"、"0.12.0"、"v0.12.0-5-g324a80c"、"main-324a80c" 等格式
const parseSemver = (v: string): [number, number, number] | null => {
  const m = v.match(/^v?(\d+)\.(\d+)\.(\d+)/)
  if (!m) return null
  return [Number(m[1]), Number(m[2]), Number(m[3])]
}

// 判断远端版本是否比本地新；任一方无法解析为语义化版本时返回 false
// （fork 自编译版本号如 "main-324a80c" 无法比较，不视为有更新）
const isNewerRelease = (remote: string, local: string): boolean => {
  const r = parseSemver(remote)
  const l = parseSemver(local)
  if (!r || !l) return false
  for (let i = 0; i < 3; i++) {
    if (r[i] !== l[i]) return r[i]! > l[i]!
  }
  return false
}

const checkUpdate = (auto = false) => {
  if (checking.value) return
  checking.value = true

  GetLatestRelease().then(release => {
    checking.value = false
    // 自动检测：仅当远端版本确实更新时才弹窗；
    // 手动检测：保留原有"版本号不同即提示"的行为
    const shouldNotify = auto ? isNewerRelease(release.tag_name, version.value) : release.tag_name != version.value
    if (shouldNotify) {
      const changelog = release.body
        ? `<div class="update-dialog">
              <p class="update-title">${t('version.update.notify')} ${release.tag_name}</p>
              <div style="height:10px;"></div>
              <div class="changelog">
                <p class="changelog-label">${t('version.update.changelog')}</p>
                <div class="prose prose-sm changelog-content">${marked.parse(release.body)}</div>
              </div>
          </div>`
        : ''
      ElMessageBox.confirm(
        changelog,
        {
          confirmButtonText: t('version.update.confirm'),
          cancelButtonText: t('version.update.cancel'),
          dangerouslyUseHTMLString: true,
          customClass: 'update-message-box',
        }
      ).then(() => {
        startUpdate(release.tag_name)
      })

      // 拦截 changelog 内的链接，用系统浏览器打开
      nextTick(() => {
        const content = document.querySelector('.changelog-content')
        if (content) {
          content.addEventListener('click', (e) => {
            const target = e.target as HTMLElement
            const anchor = target.closest('a')
            if (anchor && anchor.href) {
              e.preventDefault()
              BrowserOpenURL(anchor.href)
            }
          })
        }
      })
    } else {
      // 自动检测且无更新时保持安静，不打扰用户
      if (!auto) {
        NotifySuccess(version.value, t('version.update.latest'))
      }
    }
  }).catch(err => {
    checking.value = false
    NotifyError('Error', err)
  })
}

const startUpdate = (targetVersion: string) => {
  downloading.value = true
  downloadPercent.value = 0
  downloadedBytes.value = 0
  totalBytes.value = 0

  // 监听进度事件
  EventsOn("update:progress", (data: any) => {
    downloadPercent.value = data.percent
    downloadedBytes.value = data.downloaded
    totalBytes.value = data.total
    installing.value = data.installing ?? false
  })

  UpdateTo(targetVersion).catch(err => {
    if (err !== 'update canceled by user') {
      NotifyError('Error', err)
    }
  }).finally(() => {
    downloading.value = false
    installing.value = false
    EventsOff("update:progress")
  })
}

const handleCancelUpdate = () => {
  CancelUpdate()
}

onMounted(async () => {
  await GetVersion().then(res => {
    if (res) {
      version.value = res;
    }
  })
  if (version.value != "dev") {
    checkUpdate(true)
  }
})

onUnmounted(() => {
  EventsOff("update:progress")
})
</script>

<style>
.update-title {
  font-size: 16px;
  font-weight: 600;
  margin-bottom: 16px;
}

.changelog {
  max-height: 260px;
  overflow-y: auto;
}

.changelog-label {
  font-size: 12px;
  font-weight: 600;
  margin-bottom: 8px;
}

.update-message-box .el-message-box__message {
  text-align: center;
  width: 100%;
}

.update-message-box .changelog {
  text-align: left;
}

.update-message-box .el-message-box__btns {
  display: flex;
  justify-content: center;
  gap: 24px;
  padding: 16px 0 8px;
}

.update-message-box .el-message-box__btns button {
  width: 120px;
  height: 38px;
  font-size: 14px;
}

.update-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.7);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 9999;
}

.update-panel {
  background: var(--theme-from, #0c1a32);
  border-radius: 12px;
  padding: 32px 40px;
  min-width: 360px;
  text-align: center;
  border: 1px solid rgba(255, 255, 255, 0.1);
}

.update-panel-title {
  font-size: 16px;
  font-weight: 600;
  color: #e0e0e0;
  margin-bottom: 20px;
}

.update-panel-progress {
  margin-bottom: 8px;
}

.update-panel-bytes {
  font-size: 12px;
  color: #888;
  margin-bottom: 20px;
}

.update-panel-cancel {
  width: 100px;
}
</style>

<template>
  <!-- 下载进度面板 -->
  <div v-if="downloading" class="update-overlay">
    <div class="update-panel">
      <p class="update-panel-title">
        {{ installing ? t('version.update.installing') : `${t('version.update.downloading')} ${downloadPercent}%` }}
      </p>
      <el-progress v-if="!installing" class="update-panel-progress" :percentage="downloadPercent" :stroke-width="8"
        :show-text="false" color="#10b981" />
      <p v-if="!installing" class="update-panel-bytes">
        {{ formatBytes(downloadedBytes) }} / {{ formatBytes(totalBytes) }}
      </p>
      <el-button v-if="!installing" class="update-panel-cancel" size="small" @click="handleCancelUpdate">
        {{ t('version.update.cancel') }}
      </el-button>
    </div>
  </div>

  <el-tooltip :content="t('version.checkUpdate')" placement="bottom" effect="dark">
    <span
      class="inline-flex items-center justify-center px-2.5 py-0.5 rounded-full bg-emerald-500/20 border border-emerald-400/30 text-emerald-300 text-xs font-mono cursor-pointer hover:bg-emerald-500/30 transition-colors"
      style="--wails-draggable:no-drag" @click="checkUpdate(false)">
      {{ version }}

      <el-icon v-if="checking" class="is-loading ml-1" style="font-size: 14px;">
        <Loading />
      </el-icon>
    </span>
  </el-tooltip>
</template>