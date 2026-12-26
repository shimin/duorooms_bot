const path = require('path')
const webpack = require('webpack')
const {VueLoaderPlugin} = require('vue-loader')
const TerserPlugin = require('terser-webpack-plugin')
const MiniCssExtractPlugin = require('mini-css-extract-plugin')
const HtmlWebpackPlugin = require('html-webpack-plugin')
const {CleanWebpackPlugin} = require('clean-webpack-plugin')
const {BundleAnalyzerPlugin} = require('webpack-bundle-analyzer')

const apiPort = 12050
const devServerPort = 12051

const faviconFile = 'assets/favicon.png'

const chunks = {
  admin: path.join(__dirname, '/src/admin/main.js')
}
const fullChunks = []

const isProduction = process.env.NODE_ENV === 'production'

module.exports = {
  entry: chunks,
  output: {
    path: path.join(__dirname, 'static'),
    filename: isProduction ? '[name].[chunkhash].js' : '[name].js',
    publicPath: '/static/'
  },
  mode: isProduction ? 'production' : 'development',
  optimization: {
    splitChunks: {
      cacheGroups: {
        common: {
          name: 'common',
          chunks: chunk => !fullChunks.includes(chunk.name),
          reuseExistingChunk: true,
          priority: 1,
          minChunks: 1,
          minSize: 0,
          test: /[\\/]node_modules[\\/]/
        }
      }
    }
  },
  module: {
    rules: [
      {
        test: /\.(css|sass|scss)$/,
        use: [
          !isProduction ? 'vue-style-loader' : MiniCssExtractPlugin.loader,
          ...(!isProduction ? ['cache-loader'] : []),
          {
            loader: 'css-loader',
            options: {
              importLoaders: 1
            }
          },
          {
            loader: 'postcss-loader',
            options: {
              plugins: [
                require('postcss-import'),
                require('postcss-for'),
                require('postcss-nested'),
                require('postcss-css-variables'),
                require('postcss-simple-vars')({silent: true}),
                require('postcss-preset-env')({stage: false}),
                require('postcss-csso-7')
              ]
            }
          }
        ]
      },
      {
        test: /\.pug$/,
        loader: 'pug-plain-loader'
      },
      {
        test: /\.vue$/,
        loader: 'vue-loader',
        options: {
          preserveWhitespace: false,
          hotReload: true,
          productionMode: isProduction,
          extractCSS: true,
          loaders: {}
        }
      },
      {
        test: /\.js$/,
        loader: 'babel-loader',
        exclude: /node_modules/,
        options: {
          babelrc: false,
          cacheDirectory: !isProduction,
          presets: [['@babel/preset-env', {useBuiltIns: 'usage', corejs: 3}]]
        }
      },
      {
        test: /\.(png|jpg|jpeg|gif|svg|ico|woff|woff2?|ttf|eot|ogg)$/,
        loader: 'file-loader',
        options: {
          name: '[hash:16].[ext]',
          esModule: false
        }
      }
    ]
  },
  resolve: {
    modules: [path.join(__dirname, 'src'), path.join(__dirname, 'node_modules')],
    alias: {
      vue$: 'vue/dist/vue.esm.js',
      '~': path.join(__dirname, 'src'),
      '@': path.join(__dirname, 'assets')
    },
    extensions: ['.js', '.vue', '.css', '.scss', '.json']
  },
  performance: {
    hints: false
  },
  devtool: '#eval-source-map',
  devServer: {
    historyApiFallback: true,
    hot: true,
    overlay: true,
    noInfo: false,
    port: devServerPort,
    host: process.env.DEV_PUBLIC ? '0.0.0.0' : 'localhost',
    proxy: [
      {path: '/api/**/connect', target: `http://localhost:${apiPort}`, ws: true},
      {path: '/', target: `http://localhost:${apiPort}/`}
    ],
    stats: {
      assets: false,
      colors: true,
      timings: true,
      version: false,
      hash: false,
      chunks: true,
      chunkModules: false,
      modules: false
    }
  },
  stats: {
    children: false
  },
  plugins: [
    new webpack.DefinePlugin({
      'process.env': {
        WEBPACK_PUBLIC_PATH: "'/static/'"
      }
    }),
    //new webpack.ProvidePlugin({ _: 'lodash' })
    new VueLoaderPlugin()
  ]
}

if (isProduction) {
  module.exports.devtool = ''
  module.exports.optimization.minimize = true
  module.exports.optimization.minimizer = [
    new TerserPlugin({
      cache: true,
      parallel: true,
      sourceMap: false,
      extractComments: true
    })
  ]
  module.exports.plugins = module.exports.plugins.concat(
    new CleanWebpackPlugin(),
    new webpack.LoaderOptionsPlugin({
      minimize: true
    }),
    new MiniCssExtractPlugin({
      filename: '[name].[chunkhash].css'
    }),
    Object.keys(chunks).map(
      chunk =>
        new HtmlWebpackPlugin({
          chunks: [chunk],
          filename: `../template/${chunk}.html`,
          template: `${chunk}.html`,
          favicon: faviconFile
        })
    )
  )
}

if (process.env.ANALYZE) {
  module.exports.plugins.push(
    new BundleAnalyzerPlugin({
      analyzerMode: 'static'
    })
  )
}
