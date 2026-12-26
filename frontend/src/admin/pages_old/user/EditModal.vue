<template lang="pug">
  .modal-form.user-edit-modal
    .header Редактирование пользователя
    .body(@keydown.enter="onSave")
      text-field(v-model="username.value" :error="username.error" required label="Пользователь")
      text-field(v-model="name.value" :error="name.error" required label="Имя")
      .permissions
        label Права пользователя
        .group(v-for="group in permissionGroups" :key="group.name")
          label {{group.name}}
          .item(v-for="item in group.items" :key="item.key"
                :class="{ selected: hasPermission(item.key) }"
                @click="onPermission(item.key)") {{item.name}}
    .footer
      .btn.success(@click="onSave") Сохранить
      .btn.accent(@click="onCancel") Отменить
</template>

<script>
  import Service from '../../../service'

  import LoadingMixin from 'mixins/loading'

  import Fields from '../../../components/fields'

  export default {
    name: 'modal-user-edit',
    props: {
      user: {type: Object, default: () => {}}
    },
    mixins: [LoadingMixin],
    components: {...Fields},
    data() {
      return {
        username: {value: '', error: ''},
        name: {value: '', error: ''},
        permissions: [],
        permissionGroups: Permissions.groups
      }
    },
    created() {
      if (this.user.username) this.username.value = this.user.username
      if (this.user.name) this.name.value = this.user.name
      if (this.user.permissions && this.user.permissions.length)
        this.permissions = [...this.user.permissions]
    },
    methods: {
      onCancel() {
        this.$emit('close')
      },
      onSave() {
        this.username.error = ''
        this.name.error = ''
        if (!this.username.value.trim()) return (this.username.error = 'Обязательное поле')
        if (!this.name.value.trim()) return (this.name.error = 'Обязательное поле')
        const form = {
          username: this.username.value,
          name: this.name.value,
          permissions: this.permissions,
          avatar_url: this.user.avatar_url
        }
        this.$loading(Service.userUpdate(this.user.id, form))
          .then(() => this.$emit('success'))
          .catch(err => {
            if (err.response && err.response.status == 409)
              return (this.username.error = 'Имя уже занято')
            this.$toastHTTPError(err)
          })
      },
      hasPermission(key) {
        return this.permissions.includes(key)
      },
      onPermission(key) {
        const idx = this.permissions.findIndex(v => v == key)
        if (idx == -1) return this.permissions.push(key)
        this.permissions.splice(idx, 1)
      }
    }
  }
</script>

<style lang="scss">
  @import '../../../style/vars.scss';

  .user-edit-modal {
    .permissions {
      margin-top: 15px;

      > label {
        display: flex;
        justify-content: center;
        font-size: 18px;
      }

      .group {
        label {
          display: flex;
          margin-top: 5px;
          margin-bottom: 5px;
          font-size: 16px;
        }

        .item {
          cursor: pointer;
          user-select: none;
          display: inline-flex;
          font-size: 15px;
          border-radius: 8px;
          padding: 4px 6px;
          margin: 0 4px 4px 0;
          background-color: $border-color;
          color: $dark-color;
          &.selected {
            background-color: $success-color;
            color: $fore-color;
          }
        }
      }
    }
  }
</style>
