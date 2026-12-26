<template lang="pug">
  .photo-field
    .label(v-if="label")
      span {{label}}
      b(v-if="required") *
    .line(:class="{ error }")
      .photo(@click="onUpload")
        img(v-if="photo.photo_url" :src="photo.photo_url")
        i.fa.fa-camera(v-else)
      .controls
        span.upload(@click="onUpload") Upload photo
        span.delete(v-if="photo.photo_url" @click="onDelete") Delete photo
      .progress(:style="progress")
    .field-error(v-if="error") {{error}}
    input(type="file" ref="photo" @change="onPhotoFile")
</template>

<script>
  import Service from '../../service'
  import LoadingMixin from 'mixins/loading'

  export default {
    name: 'photo-field',
    mixins: [LoadingMixin],
    props: {
      photo: {type: Object, required: true},
      label: {type: String, default: ''},
      error: {type: String, default: ''},
      required: {type: Boolean, default: false},
      uploadField: {type: String, default: 'photo'},
      uploadURL: {type: String, required: true}
    },
    data() {
      return {
        progress: {width: '0%'}
      }
    },
    methods: {
      onDelete() {
        this.photo.photo_url = ''
        this.photo.preview_url = ''
      },
      onUpload() {
        this.$refs.photo.click()
      },
      onPhotoFile(e) {
        const file = e.target.files[0]
        this.$refs.photo.value = ''

        const request = Service.uploadFile(this.uploadField, file, this.uploadURL, percent => {
          this.progress.width = `${percent}%`
        })
        this.$loading(request)
          .then(({data}) => {
            this.photo.photo_url = data.photo_url
            this.photo.preview_url = data.preview_url
          })
          .catch(e => this.$toastHTTPError(e))
          .finally(() => (this.progress.width = '0%'))
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .photo-field {
    position: relative;
    display: flex;
    flex-direction: column;
    width: 100%;
    margin-bottom: 10px;
    background-color: $fore-color;

    > input {
      display: none;
    }

    > .label {
      position: absolute;
      left: 0;
      top: 6px;
      width: 100%;
      padding: 0 8px;
      transition: all 0.2s linear;
      display: flex;
      align-items: center;
      justify-content: flex-start;
      font-weight: 400;
      line-height: 1em;
      color: $dark-color;
      pointer-events: none;
      font-size: 14px;

      b {
        margin-left: 4px;
        color: $accent-color;
      }
    }

    > .line {
      position: relative;
      display: flex;
      flex-direction: row;
      align-items: center;
      padding: 26px 6px 6px 6px;
      border: 1px solid $border-color;
      border-radius: 3px;
      &.error {
        border-bottom: none;
        border-radius: 3px 3px 0 0;
      }

      .photo {
        width: 80px;
        height: 80px;
        overflow: hidden;
        border: 1px solid $border-dark-color;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        font-size: 40px;
        img {
          width: 100%;
          height: 100%;
          object-fit: contain;
        }
        cursor: pointer;
        background-color: $fore-color;
        &:hover {
          background-color: $fore-color-hover;
        }
        &:active {
          background-color: $fore-color-active;
        }
      }

      .controls {
        margin-left: 20px;
        display: flex;
        flex-direction: column;
        span {
          display: block;
          font-size: 17px;
          cursor: pointer;
          &.upload {
            color: $success-color;
            &:hover {
              color: $success-color-hover;
            }
          }
          &.delete {
            margin-top: 8px;
            color: $accent-color;
            &:hover {
              color: $accent-color-hover;
            }
          }
        }
      }

      .progress {
        z-index: 5;
        position: absolute;
        left: 0;
        top: 0;
        height: 100%;
        width: 0;
        opacity: 0.6;
        background-color: $success-color;
      }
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
