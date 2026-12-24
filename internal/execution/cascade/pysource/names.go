package pysource

import "strings"

// pypi are the packages whose name is not the one of the module that they give, as module=package. PyPI does not tell
// "_" from "-" nor the case of the letters, so the names that only differ in that are in sameName.
var pypi = pairs(`
	allauth=django-allauth anymail=django-anymail attr=attrs autoslug=django-autoslug axes=django-axes
	background_task=django-background-tasks bootstrap3=django-bootstrap3 bootstrap4=django-bootstrap4
	bootstrap5=django-bootstrap5 bootstrap_datepicker_plus=django-bootstrap-datepicker-plus
	bootstrapform=django-bootstrap-form bs4=beautifulsoup4 captcha=django-recaptcha ckeditor=django-ckeditor
	ckeditor_uploader=django-ckeditor cloudinary_storage=django-cloudinary-storage colorfield=django-colorfield
	compressor=django-compressor constance=django-constance cors_headers=django-cors-headers
	corsheaders=django-cors-headers countries_plus=django-countries-plus crequest=django-crequest
	crispy_forms=django-crispy-forms Crypto=pycryptodome cv2=opencv-python-headless dateutil=python-dateutil
	dbbackup=django-dbbackup debug_toolbar=django-debug-toolbar decouple=python-decouple discord=discord.py
	django_comments=django-contrib-comments django_filters=django-filter djcelery=django-celery djmoney=django-money
	docx=python-docx dotenv=python-dotenv embed_video=django-embed-video environ=django-environ fitz=PyMuPDF
	flaskext=Flask-MySQL formtools=django-formtools froala_editor=django-froala-editor git=GitPython
	google=google-auth guardian=django-guardian haystack=django-haystack hitcount=django-hitcount
	imagekit=django-imagekit import_export=django-import-export jalali_date=django-jalali-date
	jazzmin=django-jazzmin jose=python-jose jwt=PyJWT lockdown=django-lockdown magic=python-magic
	markdown_deux=django-markdown-deux markdownx=django-markdownx mathfilters=django-mathfilters
	mdeditor=django-mdeditor memcache=python-memcached model_utils=django-model-utils
	modeltranslation=django-modeltranslation mptt=django-mptt multiselectfield=django-multiselectfield
	mysql=mysql-connector-python MySQLdb=mysqlclient nested_admin=django-nested-admin
	nested_inline=django-nested-inline notifications=django-notifications-hq oauth2_provider=django-oauth-toolkit
	openid=python3-openid OpenSSL=pyOpenSSL pagedown=django-pagedown paypal=django-paypal
	phonenumber_field=django-phonenumber-field PIL=Pillow psycopg2=psycopg2-binary
	pure_pagination=django-pure-pagination pyximport=Cython qr_code=django-qr-code ratelimit=django-ratelimit
	registration=django-registration-redux rest_auth=django-rest-auth rest_framework=djangorestframework
	rest_framework_jwt=djangorestframework-jwt rest_framework_simplejwt=djangorestframework-simplejwt
	rest_framework_swagger=django-rest-swagger reversion=django-reversion sass_processor=django-sass-processor
	serial=pyserial simple_history=django-simple-history simplemathcaptcha=django-simple-math-captcha
	skimage=scikit-image sklearn=scikit-learn slugify=python-slugify social_core=social-auth-core
	social_django=social-auth-app-django socketio=python-socketio sorl=sorl-thumbnail
	star_ratings=django-star-ratings storages=django-storages suit=django-suit tagging=django-tagging
	taggit=django-taggit telegram=python-telegram-bot tinymce=django-tinymce treebeard=django-treebeard
	tz_detect=django-tz-detect webpack_loader=django-webpack-loader websocket=websocket-client
	widget_tweaks=django-widget-tweaks wkhtmltopdf=django-wkhtmltopdf yaml=PyYAML`)

// sameName are packages found often in web applications whose module has their own name. An import that is known is
// never taken for an optional one or for a module of the project.
var sameName = wordSet(`
	aiohttp alembic arrow babel bcrypt bleach boto3 celery certifi channels channels_redis chardet click cloudinary
	coreapi crispy_bootstrap4 crispy_bootstrap5 crispy_tailwind cryptography daphne dj_database_url dj_rest_auth
	django django_celery_beat django_celery_results django_cleanup django_comments_xtd django_countries
	django_extensions django_heroku django_htmx django_otp django_redis django_social_share django_summernote
	django_tables2 djoser docutils drf_spectacular drf_yasg easy_thumbnails email_validator eventlet faker flask
	flask_admin flask_babel flask_bcrypt flask_bootstrap flask_caching flask_ckeditor flask_cors flask_debugtoolbar
	flask_jwt_extended flask_limiter flask_login flask_mail flask_marshmallow flask_migrate flask_moment
	flask_mysqldb flask_restful flask_script flask_session flask_socketio flask_sqlalchemy flask_uploads flask_wtf
	gensim gevent graphene graphene_django gunicorn html5lib httpx itsdangerous jinja2 jsonfield keras lxml markdown
	marshmallow matplotlib mistune mongoengine networkx nltk numpy openai openpyxl pandas passlib paypalrestsdk
	peewee phonenumbers plotly psutil psycopg pydantic pygments pymongo pymysql pyotp pytz qrcode razorpay redis
	reportlab requests rq scipy seaborn six sqlalchemy sqlparse stripe tensorflow textblob torch tweepy twilio unidecode
	urllib3 user_agents weasyprint werkzeug whitenoise wikipedia wtforms xhtml2pdf xlrd xlsxwriter xlwt`)

// pairs reads the words "key=value" of text.
func pairs(text string) map[string]string {
	out := map[string]string{}
	for w := range strings.FieldsSeq(text) {
		key, value, _ := strings.Cut(w, "=")
		out[key] = value
	}
	return out
}
