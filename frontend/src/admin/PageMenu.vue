<template lang="pug">
  .page-menu
    .menu(:class="{ expand }")
      .header(@click="onExpand")
        i.fa.fa-reorder
        span {{pageTitle}}
        img(src="@/logo.png")
      .items
        .group(v-for="group in pageGroups")
          router-link(v-for="page in group" :key="page.title" :to="page.link")
            i.fa(:class="page.icon")
            span {{page.title}}
      .project
        .title
          img(src="@/logo.png")
          span Truth Or Dare Bot
    .content
      slot
</template>

<script>
  import pageGroups from './pages'

  export default {
    name: 'page-menu',
    props: {
      loading: {type: Boolean, required: true}
    },
    data() {
      return {
        expand: false,
        pageGroups: pageGroups
      }
    },
    computed: {
      pageTitle() {
        for (let group of pageGroups) {
          for (let page of group) {
            if (this.$route.path.startsWith(page.link)) return page.title
          }
        }
        return 'Truth Or Dare'
      }
    },
    watch: {
      $route() {
        this.expand = false
      }
    },
    methods: {
      onExpand() {
        this.expand = !this.expand
      }
    }
  }
</script>

<style lang="scss">
  @import '../style/vars.scss';

  .page-menu {
    position: relative;

    &.loading > * {
      opacity: 0.4;
      pointer-events: none;
      user-select: none;
    }

    > .loader-wave {
      background: url(~@/wave.svg) repeat-x;
      position: fixed;
      bottom: 0;
      width: 6400px;
      height: 198px;
      animation: page-menu-wave $loader-anim-time cubic-bezier(0.36, 0.45, 0.63, 0.53) infinite;
      opacity: 1;
      z-index: 1000;
    }

    > .menu {
      position: fixed;
      left: 0;
      top: 0;
      z-index: 500;

      .header {
        display: none;
      }

      display: flex;
      flex-direction: column;
      min-width: 280px;
      height: 100vh;
      transition: height 0.2s linear;
      overflow-x: hidden;
      overflow-y: auto;

      .items {
        display: flex;
        flex-direction: column;
        padding: 10px 50px 0 0;

        .group {
          display: flex;
          flex-direction: column;
          padding: 8px 0;
          border-bottom: 1px solid $border-dark-color;
          &:last-child {
            border-bottom: none;
          }

          a {
            display: flex;
            align-items: center;
            padding: 10px 0;
            margin-left: 40px;
            font-size: 15px;
            i {
              margin-top: -0.5px;
              margin-right: 15px;
              width: 20px;
              text-align: center;
            }
            color: $main-color;
            &:hover,
            &.router-link-exact-active,
            &.router-link-active:not(.exact) {
              color: $accent-color;
              font-weight: 500;
            }
          }
        }
      }

      .project {
        position: absolute;
        left: 40px;
        right: 0;
        top: calc(100vh - 50px);
        display: flex;
        flex-direction: column;
        .title {
          display: flex;
          align-items: center;
          margin-bottom: 10px;
          img {
            width: 40px;
            margin-right: 10px;
          }
          span {
            font-size: 18px;
          }
        }
      }
    }

    > .content {
      display: flex;
      width: 100%;
      min-height: 100vh;
      padding-left: 280px;
      position: relative;
      overflow: auto;

      > * {
        width: 100%;
      }
    }

    @media (max-width: 900px) {
      > .menu {
        background-color: $fore-color;
        width: 100%;
        height: 50px;
        overflow: hidden;
        &.expand {
          height: 100%;
        }

        .header {
          display: flex;
          align-items: center;
          justify-content: space-between;
          padding: 0 10px 0 15px;
          position: relative;
          border-bottom: 1px solid $border-color;
          min-height: 50px;

          img {
            width: 40px;
            flex-shrink: 0;
            pointer-events: none;
          }
          i {
            width: 35px;
            flex-shrink: 0;
            font-size: 24px;
            color: $main-color;
          }
          span {
            font-size: 18px;
          }
        }

        .items {
          padding: 10px 0 20px 0;

          .group {
            border-bottom: 1px solid $border-color;
          }
        }

        .project {
          left: 0;
          align-items: center;
        }
      }

      > .content {
        padding-left: initial;
        padding-top: 50px;
      }
    }
  }

  @keyframes page-menu-wave {
    0% {
      left: 0;
    }
    100% {
      left: -1600px;
    }
  }
</style>
