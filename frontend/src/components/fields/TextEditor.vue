<template lang="pug">
  .text-editor-field(:class="{ value: value.trim() }")
    vue-editor(v-model="localValue" :editor-toolbar="toolbar" :class="{ error }"
               use-custom-image-handler @image-added="onImageAdded")
    .field-error(v-if="error") {{error}}
    slot
</template>

<script>
  import {VueEditor} from 'vue2-editor'

  export default {
    name: 'text-editor-field',
    components: {VueEditor},
    props: {
      value: {type: String, required: true},
      error: {type: String, default: ''},
      uploadURL: {type: String, required: true},
      uploadMethod: {type: String, default: 'post'}
    },
    data() {
      return {
        localValue: this.value,
        toolbar: [
          [{header: [false, 1, 2, 3, 4, 5]}],
          ['bold', 'italic', 'underline', 'strike'],
          [{align: ''}, {align: 'center'}, {align: 'right'}, {align: 'justify'}],
          [{list: 'ordered'}, {list: 'bullet'}],
          [{indent: '-1'}, {indent: '+1'}],
          ['image', 'link', 'video'],
          ['blockquote', 'code-block'],
          [{color: []}],
          ['clean']
        ]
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
    methods: {
      onImageAdded(file, editor, cursorLocation, resetUploader) {
        const fd = new FormData()
        fd.append('file', file)
        this.$http({method: this.uploadMethod, url: this.uploadURL, data: fd})
          .then(res => {
            editor.insertEmbed(cursorLocation, 'file', res.data)
            resetUploader()
          })
          .catch(e => this.$toastHTTPError(e))
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .text-editor-field {
    position: relative;
    display: flex;
    flex-direction: column;
    width: 100%;
    margin-bottom: 10px;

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

    .ql-container {
      height: initial;
    }
    .ql-snow .ql-picker.ql-header {
      width: 115px;
    }
    .ql-picker.ql-header .ql-picker-item,
    .ql-snow .ql-picker.ql-header .ql-picker-label {
      &::before {
        content: 'Обычный' !important;
      }
      @for $i from 1 to 5 {
        &[data-value='$i']::before {
          content: 'Заголовок $i' !important;
        }
      }
    }
    .ql-snow .ql-tooltip {
      z-index: 50;
    }
    pre {
      word-break: break-all;
    }

    .ql-toolbar.ql-snow {
      border: 1px solid $border-color;
      border-radius: 3px 3px 0 0;
    }
    .ql-container.ql-snow {
      border: 1px solid $border-color;
      border-radius: 0 0 3px 3px;
    }

    .quillWrapper {
      width: 100%;

      &.error {
        .ql-toolbar.ql-snow {
          border: 1px solid $accent-color;
          border-radius: 3px 3px 0 0;
        }
        .ql-container.ql-snow {
          border-left: 1px solid $accent-color;
          border-right: 1px solid $accent-color;
          border-top: none;
          border-bottom: none;
          border-radius: 0;
        }
      }
    }
  }
</style>
