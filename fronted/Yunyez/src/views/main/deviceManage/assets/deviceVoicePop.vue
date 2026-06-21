<template>
  <el-dialog
    title="语音接入"
    v-model="deviceVoiceVisible"
    width="560px"
    :close-on-click-modal="false"
    destroy-on-close
    class="voice-dialog"
    draggable
  >
    <!--对话框头部-->
    <div class="headDialog">
      <i class="iconfont icon-xianluomao"></i>
      <span>{{ deviceSn }}</span>
    </div>
    <!--消息主体-->
    <div class="chat-area" ref="chatAreaRef">
      <TransitionGroup name="msg-fade">
        <div
          v-for="msg in messages"
          :key="msg.id"
          class="msgDialog"
          :class="msg.role"
        >
          <div class="avatar" v-if="msg.role === 'device'">
            <i class="iconfont icon-xianluomao"></i>
            <div class="bubble">
              <div class="msgText" v-if="msg.type === 'text'">
                {{ msg.content }}
              </div>
              <div
                class="msgVoice"
                v-if="msg.type === 'voice'"
                @click="playVoice(msg)"
                :class="{ playing: playingMsgId === msg.id }"
                :style="{ minWidth: voiceBubbleWidth(msg.duration) }"
              >
                <i class="iconfont icon-shengyin voice-icon"></i>
                <span class="duration">{{ msg.duration }}″</span>
                <span class="unread-dot" v-if="!msg.read"></span>
              </div>
              <div class="msgFile" v-if="msg.type === 'file'">
                <img :src="msg.fileUrl" :alt="msg.fileName" />
              </div>
            </div>
          </div>

          <div class="avatar" v-if="msg.role === 'user'">
            <div class="bubble">
              <div class="msgText" v-if="msg.type === 'text'">
                {{ msg.content }}
              </div>
              <div
                class="msgVoice"
                v-if="msg.type === 'voice'"
                @click="playVoice(msg)"
                :class="{ playing: playingMsgId === msg.id }"
                :style="{ minWidth: voiceBubbleWidth(msg.duration) }"
              >
                <span class="duration">{{ msg.duration }}″</span>
                <i class="iconfont icon-shengyin-copy voice-icon"></i>
              </div>
              <div class="msgFile" v-if="msg.type === 'file'">
                <img :src="msg.fileUrl" :alt="msg.fileName" />
              </div>
            </div>
            <el-avatar :src="userInfo.avatar" :size="30"></el-avatar>
          </div>
        </div>
      </TransitionGroup>
    </div>

    <!--消息输入-->
    <div class="input-area">
      <div class="input-wrapper">
        <el-button
          class="voiceSend-btn"
          @mouseenter="isHover = true"
          @mouseleave="isHover = false"
          @click="isVoiceView = !isVoiceView"
        >
          <i class="iconfont icon-shengyin"></i>
        </el-button>
        <el-input
          v-model="inputText"
          placeholder="输入消息..."
          @keyup.enter="sendMessage"
          class="msg-input"
          v-if="isVoiceView"
        />
        <el-button
          v-else
          class="voiceButton"
          @mousedown="startPress"
          @mouseup="endPress"
        >
          <div class="cancelVoiceRec" v-if="isRecording">上滑取消录音</div>
          按住说话
        </el-button>
        <el-button
          class="send-btn"
          @click="sendMessage"
          :disabled="!inputText.trim()"
          >发送</el-button
        >
        <!--
          文件上传（模拟）
          - action="#" : 不真实上传，占位用
          - show-file-list=false : 隐藏文件列表，避免文件名出现在输入行
          - auto-upload=false : 禁止自动上传，文件选择后由 on-change 接管
          - on-change : 校验文件并作为图片消息直接发送到聊天框
          - accept : 仅允许 JPG/PNG
        -->
        <el-upload
          class="upload"
          action="#"
          :show-file-list="false"
          :auto-upload="false"
          :on-change="handleFileChange"
          accept="image/jpeg,image/png"
        >
          <el-button circle class="add-btn">
            <i class="iconfont icon-tianjia"></i>
          </el-button>
        </el-upload>
      </div>
    </div>
    <audio ref="audioRef" style="display: none"></audio>
  </el-dialog>
</template>

<script setup>
/**
 * deviceVoicePop.vue — 语音接入对话框
 *
 * 功能概览：
 * 1. 文本消息收发：输入文字 → 发送 → 模拟设备回复
 * 2. 语音消息录制：长按录音按钮 → MediaRecorder 采集 → 松开发送语音气泡
 * 3. 语音消息播放：点击语音气泡 → <audio> 播放
 * 4. 文件/图片发送：选择本地图片 → 模拟上传 → 以图片气泡展示在聊天区
 *
 * 消息对象结构：
 *   { id, role: 'user'|'device', type: 'text'|'voice'|'file', ... }
 */

import { computed, ref, nextTick, watch } from "vue";

// ==================== 基础状态 ====================

const isHover = ref(false);                                        // 切换按钮 hover 态
const userInfo = JSON.parse(localStorage.getItem("userInfo"));     // 当前登录用户信息

// ==================== Props & Emits ====================

const props = defineProps({
  deviceSn: { type: String, default: "" },                         // 设备序列号
  deviceVoiceVisible: { type: Boolean, default: false },           // 对话框显隐
});

const emit = defineEmits(["update:deviceVoiceVisible"]);

/** v-model 双向绑定：对话框显隐 */
const deviceVoiceVisible = computed({
  get: () => props.deviceVoiceVisible,
  set: (val) => emit("update:deviceVoiceVisible", val),
});

const isVoiceView = ref(true);  // true=文字输入模式 / false=语音录制模式

// ==================== 录音相关变量 ====================

let pressTimer = null;               // 长按计时器（300ms 触发录音）
let isLongPressing = ref(false);     // 是否处于长按状态
let startY = 0;                      // 按下时的 Y 坐标（用于检测上滑取消）
let currentY = 0;                    // 当前鼠标 Y 坐标
let mediaRecorder = null;            // MediaRecorder 实例
let audioChunks = [];                // 录音数据分片
let startRecordingTime = ref(0);     // 录音开始时间戳（用于计算时长）
const audioRef = ref(null);          // <audio> 元素引用（播放语音消息）
const playingMsgId = ref(null);      // 当前正在播放的语音消息 ID
const isRecording = ref(false);      // 是否正在录音（控制 UI 状态）

// ==================== 聊天消息 ====================

/** 消息列表，初始有一条设备欢迎语 */
const messages = ref([
  {
    id: 1,
    type: "text",
    role: "device",
    content: "你好这里是云也子设备,有什么可以帮助你的？",
  },
]);

const inputText = ref("");           // 输入框文本
const chatAreaRef = ref(null);       // 聊天区域 DOM 引用

// ==================== 文本消息 ====================

/** 发送文本消息 → 模拟设备 500ms 后回复 */
const sendMessage = () => {
  const text = inputText.value.trim();
  if (!text) return;

  // 用户消息
  messages.value.push({
    id: Date.now(),
    role: "user",
    type: "text",
    content: text,
  });
  inputText.value = "";

  // 模拟设备回复
  setTimeout(() => {
    messages.value.push({
      id: Date.now() + 1,
      type: "text",
      role: "device",
      content: "收到你的消息了！",
      avatar: "/bot.png",
    });
  }, 500);
};

// ==================== 聊天滚动 ====================

/** 监听消息变化，自动滚到底部 */
watch(
  messages,
  async () => {
    await nextTick();
    if (chatAreaRef.value)
      chatAreaRef.value.scrollTop = chatAreaRef.value.scrollHeight;
  },
  { deep: true }
);

/** 对话框打开时滚动到底部（等 DOM 渲染完 + 100ms 缓冲） */
watch(deviceVoiceVisible, async (newVal) => {
  if (newVal) {
    await nextTick();
    setTimeout(async () => {
      if (chatAreaRef.value)
        chatAreaRef.value.scrollTop = chatAreaRef.value.scrollHeight;
    }, 100);
  }
});

// ==================== 语音录制：长按交互 ====================

/**
 * 按下录音按钮
 * - 记录起始 Y 坐标
 * - 300ms 后进入录音状态
 */
const startPress = (e) => {
  startY = e.clientY;
  if (pressTimer) clearTimeout(pressTimer);
  pressTimer = setTimeout(() => {
    isLongPressing.value = true;
    isRecording.value = true;
    window.addEventListener("mousemove", onMouseMove);  // 监听滑动取消
    startRecording();
  }, 300);
};

/**
 * 长按期间鼠标移动
 * - 上滑超过 30px 视为取消录音
 */
const onMouseMove = (e) => {
  currentY = e.clientY;
  if (startY - currentY > 30) {
    // 上滑取消
    window.removeEventListener("mousemove", onMouseMove);
    isRecording.value = false;
    isLongPressing.value = false;
    if (pressTimer) clearTimeout(pressTimer);
    if (mediaRecorder && mediaRecorder.state === "recording") {
      mediaRecorder.stop();
      mediaRecorder.stream.getTracks().forEach((track) => track.stop());
    }
  }
};

/**
 * 松开录音按钮
 * - 若已进入长按录音状态，停止录音并发送语音消息
 */
const endPress = () => {
  if (pressTimer) {
    clearTimeout(pressTimer);
    pressTimer = null;
  }
  isRecording.value = false;
  window.removeEventListener("mousemove", onMouseMove);
  if (isLongPressing.value) {
    isLongPressing.value = false;
    stopRecordingAndSend();
  }
};

// ==================== 语音录制：MediaRecorder ====================

/** 请求麦克风权限并开始录音 */
const startRecording = async () => {
  try {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    // 如果在获取权限期间已松开，直接释放
    if (!isLongPressing.value) {
      stream.getTracks().forEach((t) => t.stop());
      return;
    }
    startRecordingTime.value = Date.now();
    mediaRecorder = new MediaRecorder(stream);
    audioChunks = [];
    mediaRecorder.ondataavailable = (e) => {
      audioChunks.push(e.data);
    };
    mediaRecorder.start();
  } catch (err) {
    console.error("麦克风权限获取失败:", err);
    isRecording.value = false;
    isLongPressing.value = false;
  }
};

/**
 * 停止录音，将音频 Blob 转为本地 URL，作为语音消息发送
 */
const stopRecordingAndSend = () => {
  if (!mediaRecorder || mediaRecorder.state !== "recording") return;
  mediaRecorder.onstop = () => {
    const blob = new Blob(audioChunks, { type: "audio/webm" });
    const url = URL.createObjectURL(blob);
    const duration = Math.floor((Date.now() - startRecordingTime.value) / 1000);
    sendVoiceMessage(url, duration);
  };
  mediaRecorder.stop();
  mediaRecorder.stream.getTracks().forEach((track) => track.stop());
};

/** 将语音消息推入聊天列表 */
const sendVoiceMessage = (url, duration) => {
  messages.value.push({
    id: Date.now(),
    role: "user",
    type: "voice",
    voiceUrl: url,
    duration: duration,
  });
  nextTick(() => {
    if (chatAreaRef.value)
      chatAreaRef.value.scrollTop = chatAreaRef.value.scrollHeight;
  });
};

// ==================== 语音播放 ====================

/**
 * 点击语音气泡播放 / 暂停
 * - 再次点击同一气泡 → 暂停
 * - 点击其他气泡 → 切换播放
 */
const playVoice = (msg) => {
  const audio = audioRef.value;
  if (playingMsgId.value === msg.id && !audio.paused) {
    // 暂停当前
    audio.pause();
    playingMsgId.value = null;
    return;
  }
  // 播放新的
  audio.src = msg.voiceUrl;
  audio.play();
  playingMsgId.value = msg.id;
  msg.read = true;  // 标记已读，隐藏未读红点
  audio.onended = () => {
    playingMsgId.value = null;
  };
};

// ==================== 语音气泡宽度 ====================

/**
 * 根据语音时长动态计算气泡宽度
 * 1″ → 64px，60″ → 250px，线性插值
 */
const voiceBubbleWidth = (duration) => {
  const minW = 64,
    maxW = 250,
    minD = 1,
    maxD = 60;
  const clamped = Math.max(minD, Math.min(maxD, duration));
  return `${Math.round(
    minW + ((clamped - minD) / (maxD - minD)) * (maxW - minW)
  )}px`;
};

// ==================== 文件/图片上传（模拟） ====================

/**
 * 文件选择回调（模拟上传）
 * 选择文件后不经过后端，直接将本地预览图作为消息发送到聊天框
 * @param {Object} uploadFile - el-upload 的 on-change 回调参数，uploadFile.raw 为原生 File 对象
 */
const handleFileChange = (uploadFile) => {
  const file = uploadFile.raw;
  if (!file) return;

  // 1. 校验文件类型：仅允许 JPG / PNG
  const isJpgOrPng = file.type === "image/jpeg" || file.type === "image/png";
  if (!isJpgOrPng) {
    ElMessage.error("只能上传 JPG/PNG 格式的图片！");
    return;
  }

  // 2. 校验文件大小：不超过 2MB
  const isLt2M = file.size / 1024 / 1024 < 2;
  if (!isLt2M) {
    ElMessage.error("文件大小不能超过 2MB！");
    return;
  }

  // 3. 生成本地预览 URL（模拟上传到服务器后的回显地址）
  const fileUrl = URL.createObjectURL(file);

  // 4. 以图片消息形式推入聊天列表
  messages.value.push({
    id: Date.now(),
    role: "user",
    type: "file",
    fileName: file.name,
    fileUrl: fileUrl,
  });

  // 5. 模拟设备端自动回复
  setTimeout(() => {
    messages.value.push({
      id: Date.now() + 1,
      type: "text",
      role: "device",
      content: `收到你发送的文件：${file.name}`,
    });
    nextTick(() => {
      if (chatAreaRef.value)
        chatAreaRef.value.scrollTop = chatAreaRef.value.scrollHeight;
    });
  }, 500);

  // 滚动到底部
  nextTick(() => {
    if (chatAreaRef.value)
      chatAreaRef.value.scrollTop = chatAreaRef.value.scrollHeight;
  });
};
</script>

<style lang="scss" scoped>
$accent: #7b9cc8;

// ============ Dialog Overrides ============
:deep(.el-dialog) {
  border-radius: var(--radius-lg);
  overflow: hidden;
  border: 1px solid var(--border-subtle);
  background: var(--bg-elevated);
  box-shadow: var(--shadow-lg);
}

:deep(.el-dialog__header) {
  padding: 0;
  margin: 0;
  border-bottom: none;
}
:deep(.el-dialog__title) {
  display: none;
}

:deep(.el-dialog__headerbtn) {
  top: 16px;
  right: 16px;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  color: rgba(0, 0, 0, 0.4);
  font-size: 16px;
  &:hover {
    background: rgba(0, 0, 0, 0.06);
    color: #333;
  }
}

:deep(.el-dialog__body) {
  padding: 0;
}

// ============ Header ============
.headDialog {
  background: #faf8f5;
  display: flex;
  align-items: center;
  padding: 16px 24px;
  color: var(--text-primary);
  position: relative;

  &::after {
    content: "";
    position: absolute;
    bottom: 0;
    left: 0;
    right: 0;
    height: 2px;
    background: linear-gradient(90deg, $accent, var(--accent-400), $accent);
    opacity: 0.6;
  }
  i {
    margin-right: 12px;
    font-size: 26px;
    color: $accent;
  }
  span {
    font-size: 15px;
    font-weight: 600;
    letter-spacing: 0.5px;
  }
}

// ============ Chat Area ============
.chat-area {
  background: #f5f2ed;
  padding: 18px 16px;
  height: 340px;
  overflow-y: auto;
  overscroll-behavior: contain;
  &::-webkit-scrollbar {
    width: 4px;
  }
  &::-webkit-scrollbar-track {
    background: transparent;
  }
  &::-webkit-scrollbar-thumb {
    background: rgba(0, 0, 0, 0.1);
    border-radius: 2px;
  }
}

// ============ Messages ============
.msgDialog {
  padding: 5px 0;
  display: flex;
  align-items: flex-end;

  .avatar {
    display: flex;
    align-items: flex-end;
    gap: 8px;
    > i {
      flex-shrink: 0;
      width: 34px;
      height: 34px;
      background: var(--bg-elevated);
      border-radius: 50%;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 18px;
      color: $accent;
      border: 1px solid var(--border-subtle);
      box-shadow: var(--shadow-sm);
    }
  }
  .bubble {
    max-width: 300px;
    padding: 12px 16px;
    font-size: 14px;
    line-height: 1.6;
    word-break: break-word;
    &:has(.msgVoice) {
      padding: 8px 14px;
      width: fit-content;
    }
  }
}

// Device (left)
.device {
  justify-content: flex-start;
  .bubble {
    background: var(--bg-elevated);
    color: var(--text-primary);
    border-radius: 16px 16px 16px 4px;
    box-shadow: var(--shadow-sm);
    &:has(.msgVoice) {
      text-align: left;
    }
  }
}

// User (right)
.user {
  justify-content: flex-end;
  .bubble {
    background: linear-gradient(135deg, var(--accent-600), var(--accent-500));
    color: #fff;
    border-radius: 16px 16px 4px 16px;
    &:has(.msgVoice) {
      text-align: right;
    }
  }
  .el-avatar {
    flex-shrink: 0;
    box-shadow: var(--shadow-sm);
  }
}

// ============ File / Image Bubbles ============
.msgFile {
  img {
    max-width: 240px;
    max-height: 200px;
    border-radius: 8px;
    display: block;
    cursor: pointer;
    transition: transform 0.2s ease;
    &:hover {
      transform: scale(1.02);
    }
  }
}

// ============ Voice Bubbles ============
.msgVoice {
  display: flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
  user-select: none;
  position: relative;
  padding: 0;
  transition: min-width 0.25s ease;

  .duration {
    font-size: 12px;
    flex-shrink: 0;
  }
  .unread-dot {
    position: absolute;
    top: 0;
    right: -2px;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: $accent;
  }
  .voice-icon {
    font-size: 20px;
    flex-shrink: 0;
    transition: all 0.2s ease;
  }
  &.playing .voice-icon {
    animation: voicePulse 0.65s ease-in-out infinite;
  }
}

.device .msgVoice {
  justify-content: flex-start;
  .duration {
    color: var(--text-muted);
  }
}

.user .msgVoice {
  justify-content: flex-end;
  .voice-icon {
    transform: scaleX(-1);
  }
  .duration {
    color: rgba(255, 255, 255, 0.75);
  }
}

// ============ Input Area ============
.input-area {
  padding: 14px 0;
  background: var(--bg-elevated);
  border-top: 1px solid var(--border-subtle);
}

.input-wrapper {
  display: flex;
  align-items: center;
  gap: 10px;
}

.voiceSend-btn {
  width: 38px !important;
  height: 38px !important;
  min-width: 38px;
  border-radius: 50% !important;
  border: 1px solid var(--border-default) !important;
  background: var(--bg-deep) !important;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  transition: all 0.25s ease;
  i {
    font-size: 18px;
    color: var(--text-muted);
    transition: color 0.25s;
  }

  // 穿透 el-button 内部样式覆盖 hover 态
  &:hover {
    background: rgba(123, 156, 200, 0.12) !important;
    border-color: $accent !important;
    i {
      color: $accent;
    }
  }
  &:active {
    background: rgba(123, 156, 200, 0.2) !important;
    i {
      color: darken($accent, 10%);
    }
  }

  // 确保 el-button 的内部 span 不影响布局
  :deep(span) {
    display: flex;
    align-items: center;
    justify-content: center;
  }
}

.msg-input {
  flex: 1;
  :deep(.el-input__wrapper) {
    height: 42px;
    box-sizing: border-box;
    border-radius: 20px;
    padding: 6px 16px;
    background: var(--bg-deep);
    border: 1px solid var(--border-default);
    box-shadow: none;
    transition: all 0.25s;
    &:hover {
      background: #f0ede7;
      border-color: var(--border-strong);
    }
    &.is-focus {
      background: #fff;
      border-color: $accent;
      box-shadow: 0 0 0 3px rgba(123, 156, 200, 0.1);
    }
  }
  :deep(.el-input__inner) {
    font-size: 14px;
    color: var(--text-primary);
    &::placeholder {
      color: var(--text-muted);
    }
  }
}

.voiceButton {
  flex: 1;
  height: 42px;
  border-radius: 20px;
  margin: 0;
  position: relative;
  background: var(--bg-deep);
  border: 1px solid var(--border-default);
  color: var(--text-muted);
  font-size: 14px;
  font-weight: 500;
  transition: all 0.2s;
  &:hover {
    background: #f0ede7;
    border-color: var(--border-strong);
    color: var(--text-secondary);
  }
  &:active {
    background: rgba(123, 156, 200, 0.08);
    border-color: $accent;
    color: $accent;
  }
}

.cancelVoiceRec {
  position: absolute;
  bottom: calc(100% + 14px);
  left: 50%;
  transform: translateX(-50%);
  width: 90%;
  max-width: 240px;
  background: rgba(30, 30, 28, 0.9);
  backdrop-filter: blur(12px);
  border: 1px solid var(--border-default);
  color: #fff;
  text-align: center;
  padding: 10px 20px;
  border-radius: 12px;
  font-size: 13px;
  font-weight: 500;
  z-index: 100;
  animation: slideUp 0.2s ease;
  white-space: nowrap;
  &::after {
    content: "";
    position: absolute;
    bottom: -6px;
    left: 50%;
    transform: translateX(-50%);
    width: 0;
    height: 0;
    border-left: 6px solid transparent;
    border-right: 6px solid transparent;
    border-top: 6px solid rgba(30, 30, 28, 0.9);
  }
}

.send-btn {
  flex-shrink: 0;
  height: 38px;
  width: 60px;
  padding: 0;
  border-radius: 19px;
  font-size: 14px;
  font-weight: 600;
  background: linear-gradient(135deg, var(--accent-600), var(--accent-500));
  border: none;
  color: #fff;
  letter-spacing: 1px;
  transition: all 0.25s;
  margin: 0;
  &:hover {
    background: linear-gradient(135deg, var(--accent-500), var(--accent-400));
    transform: translateY(-1px);
    box-shadow: 0 4px 14px var(--accent-glow);
  }
  &:active {
    transform: translateY(0);
  }
  &.is-disabled {
    background: var(--border-subtle);
    color: var(--text-muted);
    box-shadow: none;
    &:hover {
      transform: none;
      box-shadow: none;
    }
  }
}
.upload {
  display: flex;
  align-items: center;
  justify-content: center;
}
.add-btn {
  margin: 0;

  i {
    font-size: 18px;
    color: var(--text-muted);
    transition: color 0.25s;
  }
  &:hover {
    background: rgba(123, 156, 200, 0.12) !important;
    border-color: $accent !important;
    i {
      color: $accent;
    }
  }
}
// ============ Transitions ============
.msg-fade-enter-active {
  transition: all 0.35s ease-out;
}
.msg-fade-leave-active {
  transition: all 0.2s ease-in;
}
.msg-fade-enter-from {
  opacity: 0;
  transform: translateY(10px) scale(0.97);
}
.msg-fade-leave-to {
  opacity: 0;
}

@keyframes voicePulse {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.25;
  }
}

@keyframes slideUp {
  from {
    opacity: 0;
    transform: translateX(-50%) translateY(6px);
  }
  to {
    opacity: 1;
    transform: translateX(-50%) translateY(0);
  }
}
</style>
