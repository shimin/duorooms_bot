<template lang="pug">
  .text-area-field(:class="{ focus, value: value.trim() }")
    .label(v-if="label")
      span {{label}}
      b(v-if="required") *
    textarea(v-model="localValue" v-bind="$attrs" :class="{ error }" ref="area"
             @focus="focus = true" @blur="focus = false")
    .field-error(v-if="error") {{error}}
    slot
</template>

<script>
  export default {
    name: 'text-area-field',
    props: {
      value: {type: String, required: true},
      label: {type: String, default: ''},
      error: {type: String, default: ''},
      required: {type: Boolean, default: false}
    },
    data() {
      return {
        localValue: this.value,
        focus: false,
        resizeInterval: null
      }
    },
    watch: {
      value(v) {
        this.localValue = v
      },
      localValue(v) {
        this.$emit('input', v)
      }
    },
    mounted() {
      this.resizeInterval = setInterval(this.resizeArea)
    },
    destroyed() {
      clearInterval(this.resizeInterval)
    },
    methods: {
      resizeArea() {
        const area = this.$refs.area
        area.style.height = `${area.scrollHeight}px`
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .text-area-field {
    margin-bottom: 10px;
    position: relative;
    display: flex;
    flex-direction: column;
    width: 100%;
    background-color: $fore-color;
    border-radius: 3px;

    textarea {
      border-radius: 3px;
      width: 100%;
      min-height: 80px;
      padding: 24px 8px 0 8px;
      font-size: 17px;
      font-weight: 400;
      outline: none;
      appearance: none;
      overflow: hidden;
      resize: none;
      background-color: transparent;

      border: 1px solid $border-color;
      &.error {
        border: 1px solid $accent-color;
        border-bottom: none;
        border-radius: 3px 3px 0 0;
      }
    }

    .label {
      position: absolute;
      left: 10px;
      top: 19px;
      width: 100%;
      padding: 0 8px;
      transition: all 0.2s linear;
      display: flex;
      align-items: center;
      justify-content: flex-start;
      font-size: 17px;
      font-weight: 400;
      line-height: 1em;
      color: $dark-color;
      pointer-events: none;

      b {
        margin-left: 4px;
        color: $accent-color;
      }
    }

    &.focus .label {
      color: $main-color;
    }
    &.value .label,
    &.focus .label {
      left: 0px;
      top: 6px;
      font-size: 14px;
    }

    .field-error {
      width: 100%;
      height: auto;
      overflow-x: hidden;
      color: $accent-color;
      word-wrap: normal;
      font-size: 15px;
      padding: 3px 6px;
      border-radius: 0 0 3px 3px;
      border: 1px solid $accent-color;
    }
  }
</style>
