<template lang="pug">
  .number-field(:class="{ bold, center, focus, value: localValue }")
    .label(v-if="label")
      span {{label}}
      b(v-if="required") *
    input(inputmode="numeric" parrent="[0-9\-\.]*"
          v-model="localValue" v-bind="$attrs" :class="{ error }"
          @focus="onFocus(true)" @blur="onFocus(false)")
    .field-error(v-if="error") {{error}}
    slot
</template>

<script>
  export default {
    name: 'number-field',
    props: {
      value: {type: Number, required: true},
      positive: {type: Boolean, default: false},
      label: {type: String, default: ''},
      error: {type: String, default: ''},
      required: {type: Boolean, default: false},
      center: {type: Boolean, default: false},
      bold: {type: Boolean, default: false}
    },
    data() {
      return {
        localValue: '',
        focus: false
      }
    },
    created() {
      const val = this.value < 0 && this.positive ? 0 : this.value
      this.localValue = val ? String(val) : ''
    },
    watch: {
      value(v) {
        v = v < 0 && this.positive ? 0 : v
        this.localValue = String(v)
      },
      localValue(v) {
        if (v) {
          v = this.clearNumber(v)
          this.localValue = v
        }
        const num = Number(v)
        this.$emit('input', num ? num : 0)
      }
    },
    methods: {
      onFocus(active) {
        this.focus = active
      },
      clearNumber(v) {
        v = v.replace(/[^\d^\-^\.]/g, '')
        if (!this.positive && v === '-') return v
        const sign = v[0] === '-' && !this.positive ? '-' : ''
        v = v.replace(/\-/g, '').replace(/^00+/, '')
        return v ? sign + v : '0'
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .number-field {
    position: relative;
    display: flex;
    flex-direction: column;
    width: 100%;
    margin-bottom: 10px;
    background-color: $fore-color;
    border-radius: 3px;

    input {
      border-radius: 3px;
      width: 100%;
      height: 55px;
      padding: 20px 8px 0 8px;
      font-size: 17px;
      font-weight: 400;
      outline: none;
      appearance: none;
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

    &.center {
      .label {
        justify-content: center;
        left: 0px;
      }
      input {
        text-align: center;
      }
      .field-error {
        text-align: center;
      }
    }
    &.bold input {
      font-weight: 700;
      font-size: 22px;
      letter-spacing: 2px;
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
