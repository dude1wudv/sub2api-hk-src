<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { TICKET_MAX_IMAGE_BYTES, type TicketDraft } from '@/api/tickets'
import { UiButton } from '@/ui'

const props = defineProps<{ create?: boolean; admin?: boolean; busy: boolean }>()
const emit = defineEmits<{ submit: [draft: TicketDraft] }>()
const { locale } = useI18n()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const subject = ref('')
const userId = ref('')
const body = ref('')
const image = ref<File>()
const imageInput = ref<HTMLInputElement>()
const imageError = ref('')
const preview = ref('')
const imageHelpId = useId()
const dragging = ref(false)

watch(image, (file, _previous, onCleanup) => {
  preview.value = file ? URL.createObjectURL(file) : ''
  const url = preview.value
  if (url) onCleanup(() => URL.revokeObjectURL(url))
})

const valid = computed(() => (body.value.trim() || image.value) &&
  (!props.create || (subject.value.trim() && (!props.admin || /^[1-9]\d{0,18}$/.test(userId.value)))))

function chooseImage(files: FileList | null) {
  if (props.busy || !files?.length) return
  const file = files[0]
  imageError.value = ''
  if (files.length > 1) {
    imageError.value = copy('每次只能添加一张图片。', 'Attach one image at a time.')
  } else if (file.size > TICKET_MAX_IMAGE_BYTES) {
    imageError.value = copy('图片须小于或等于 3 MB。', 'Choose an image up to 3 MB.')
  } else if (!file.size || !/\.(png|jpe?g)$/i.test(file.name) || (file.type && !/^image\/(png|jpeg)$/i.test(file.type))) {
    imageError.value = copy('请选择 PNG 或 JPEG 图片。', 'Choose a PNG or JPEG image.')
  } else {
    image.value = file
  }
  if (imageInput.value) imageInput.value.value = ''
}

function pasteImage(event: ClipboardEvent) {
  const files = event.clipboardData?.files
  if (!files?.length || props.busy) return
  event.preventDefault()
  chooseImage(files)
}

function dragOver(event: DragEvent) {
  if (!event.dataTransfer?.types.includes('Files')) return
  event.preventDefault()
  dragging.value = !props.busy
}

function dropImage(event: DragEvent) {
  dragging.value = false
  if (!event.dataTransfer?.files.length) return
  event.preventDefault()
  chooseImage(event.dataTransfer.files)
}

function removeImage() {
  image.value = undefined
  imageError.value = ''
  if (imageInput.value) imageInput.value.value = ''
}

function submit() {
  if (!valid.value || props.busy) return
  emit('submit', {
    subject: props.create ? subject.value.trim() : undefined,
    userId: props.create && props.admin ? userId.value : undefined,
    body: body.value.trim(),
    image: image.value,
  })
}
</script>

<template>
  <form
    class="min-w-0 space-y-4 rounded-[var(--radius-control)]"
    :class="{ 'outline outline-2 outline-offset-4 outline-[var(--atelier-focus)]': dragging }"
    @submit.prevent="submit"
    @paste="pasteImage"
    @dragover="dragOver"
    @dragleave="dragging = false"
    @drop="dropImage"
  >
    <label v-if="create && admin" class="block space-y-1.5">
      <span class="text-sm font-medium">{{ copy('用户 ID', 'User ID') }}</span>
      <input v-model.trim="userId" inputmode="numeric" maxlength="19" required :disabled="busy" class="atelier-input w-full">
    </label>
    <label v-if="create" class="block space-y-1.5">
      <span class="text-sm font-medium">{{ copy('主题', 'Subject') }}</span>
      <input v-model="subject" maxlength="120" required :disabled="busy" class="atelier-input w-full">
    </label>
    <label class="block space-y-1.5">
      <span class="text-sm font-medium">{{ create ? copy('问题描述', 'Description') : copy('回复', 'Reply') }}</span>
      <textarea v-model="body" rows="4" maxlength="4000" :disabled="busy" class="atelier-input w-full resize-y py-2" />
    </label>
    <div class="space-y-2">
      <p :id="imageHelpId" class="text-sm text-[var(--atelier-ink-secondary)]">
        {{ dragging ? copy('松开以添加图片', 'Drop to attach') : copy('可粘贴或拖入一张 PNG 或 JPEG 图片，最多 3 MB。', 'Paste or drop one PNG or JPEG, up to 3 MB.') }}
      </p>
      <input
        ref="imageInput" type="file" accept=".png,.jpg,.jpeg,image/png,image/jpeg" :disabled="busy"
        class="hidden" @change="chooseImage(($event.target as HTMLInputElement).files)"
      >
      <div class="flex flex-wrap gap-2">
        <UiButton variant="secondary" size="lg" :disabled="busy" :aria-describedby="imageHelpId" @click="imageInput?.click()">
          {{ image ? copy('更换图片', 'Change image') : copy('添加图片', 'Attach image') }}
        </UiButton>
        <UiButton v-if="image" variant="ghost" size="lg" :disabled="busy" @click="removeImage">
          {{ copy('移除图片', 'Remove image') }}
        </UiButton>
      </div>
      <figure v-if="image" class="min-w-0 space-y-1.5">
        <img
          v-if="preview" :src="preview" :alt="copy('待上传图片预览', 'Image to upload')"
          class="block max-h-48 max-w-full rounded-[var(--radius-control)] object-contain"
          @error="preview = ''"
        >
        <figcaption class="text-sm text-[var(--atelier-ink-secondary)] [overflow-wrap:anywhere]">{{ image.name }}</figcaption>
      </figure>
      <p v-if="imageError" role="alert" class="text-sm text-[var(--atelier-err)]">{{ imageError }}</p>
    </div>
    <UiButton size="lg" type="submit" class="w-full sm:w-auto" :disabled="!valid" :loading="busy">
      {{ create ? copy('提交工单', 'Submit ticket') : copy('发送回复', 'Send reply') }}
    </UiButton>
  </form>
</template>
