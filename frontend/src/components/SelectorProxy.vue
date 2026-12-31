<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { GetProxySettings, SetProxySettings } from '../../wailsjs/go/handler/App'

const { t } = useI18n()
const showPanel = ref(false)
const mode = ref('system')
const customURL = ref('')
const saving = ref(false)

const modeOptions = [
  { value: 'system', labelKey: 'proxy.modeSystem', hintKey: 'proxy.modeSystemHint' },
  { value: 'direct', labelKey: 'proxy.modeDirect', hintKey: 'proxy.modeDirectHint' },
  { value: 'custom', labelKey: 'proxy.modeCustom', hintKey: 'proxy.modeCustomHint' }
]

const openPanel = async () => {
  showPanel.value = true
  try {
    const settings = await GetProxySettings()
    mode.value = settings?.mode || 'system'
    customURL.value = settings?.url || ''
  } catch (err) {
    console.error(err)
    ElMessage.error(t('proxy.loadFailed'))
  }
}

const saveProxy = async () => {
  if (mode.value === 'custom' && !customURL.value.trim()) {
    ElMessage.warning(t('proxy.urlRequired'))
    return
  }
  saving.value = true
  try {
    await SetProxySettings(mode.value, customURL.value.trim())
    ElMessage.success(t('proxy.saved'))
    showPanel.value = false
  } catch (err: any) {
    console.error(err)
    const msg = typeof err === 'string' ? err : err?.message || ''
    if (msg.includes('proxy.url.invalid')) {
      ElMessage.error(t('proxy.invalidUrl'))
    } else {
      ElMessage.error(t('proxy.saveFailed'))
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="relative">
    <!-- 代理设置按钮 -->
    <el-tooltip :content="t('proxy.change')" placement="bottom" effect="dark">
      <button
        @click="openPanel"
        class="p-1.5 rounded-full hover:bg-white/10 text-white/80 hover:text-white transition-colors flex items-center"
      >
        <i-mdi-lan-connect class="h-6 w-6" />
      </button>
    </el-tooltip>

    <div v-if="showPanel" class="fixed inset-0 z-40" @click="showPanel = false"></div>

    <!-- 代理设置弹窗 -->
    <div v-if="showPanel" class="absolute right-0 mt-2 w-96 p-4 bg-gray-800 rounded-lg shadow-xl z-50 border border-gray-700">
      <h3 class="text-lg font-semibold text-gray-200 mb-4">{{ t('proxy.title') }}</h3>

      <div class="mb-4 space-y-2">
        <label
          v-for="option in modeOptions"
          :key="option.value"
          class="flex items-start gap-3 p-3 rounded-lg border cursor-pointer transition-colors"
          :class="mode === option.value
            ? 'border-orange-500 bg-orange-500/10'
            : 'border-gray-600 hover:border-gray-500'"
        >
          <input type="radio" :value="option.value" v-model="mode" class="mt-1 accent-orange-500">
          <div>
            <div class="text-sm font-medium text-gray-200">{{ t(option.labelKey) }}</div>
            <div class="text-xs text-gray-400 mt-0.5">{{ t(option.hintKey) }}</div>
          </div>
        </label>
      </div>

      <div v-if="mode === 'custom'" class="mb-6">
        <label class="block text-sm font-medium text-gray-300 mb-2">{{ t('proxy.customUrl') }}</label>
        <input
          v-model="customURL"
          type="text"
          :placeholder="t('proxy.urlPlaceholder')"
          class="w-full px-3 py-2 bg-gray-700 border border-gray-600 rounded-lg text-gray-200 text-sm placeholder-gray-500 focus:outline-none focus:border-orange-500"
        />
      </div>

      <div class="flex justify-end gap-3">
        <button
          @click="showPanel = false"
          class="px-4 py-2 rounded-lg text-sm text-gray-300 hover:bg-gray-700 transition-colors"
        >
          {{ t('proxy.cancel') }}
        </button>
        <button
          @click="saveProxy"
          :disabled="saving"
          class="px-4 py-2 rounded-lg text-sm text-white bg-orange-500 hover:bg-orange-600 disabled:opacity-50 transition-colors"
        >
          {{ t('proxy.save') }}
        </button>
      </div>
    </div>
  </div>
</template>
